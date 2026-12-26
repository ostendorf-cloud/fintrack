// SPDX-License-Identifier: Elastic-2.0

// Package push keeps the devices on which a person switched notifications on and sends them a web
// push when a bank consent ends soon or a sync keeps failing. Push is off without a VAPID key pair.
//
// No log line and no error of this package holds the address of a device or a key: the address is
// enough to send to it, so a line names the id of the subscription.
package push

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// The kinds of a message. The service worker of the web app has a text for each.
const (
	KindConsentEnding = "consent_ending"
	KindSyncFailing   = "sync_failing"
)

const (
	// consentWarning is how long before the end of a consent its message goes out. The banner of the
	// web app warns for as long: consentWarning in apps/app/app/utils/bank.ts.
	consentWarning = 14 * 24 * time.Hour
	// failingFor is how long a connection has no successful sync before its failures are reported.
	failingFor = 24 * time.Hour
	// interval is how often the due messages are sent.
	interval = 15 * time.Minute
	// devicesKept is how many devices of a person are kept, the newest ones.
	devicesKept = 20
	// timeToLive is how long a push service keeps a message for a device it cannot reach.
	timeToLive = 24 * time.Hour
	// cleanupTimeout is what a write after a send may take while the server stops.
	cleanupTimeout = 5 * time.Second

	maxEndpoint = 2000
)

// Options are the inputs of a Service.
type Options struct {
	Pool *pgxpool.Pool
	// PublicKey and PrivateKey are the VAPID key pair. Without them push is off.
	PublicKey  string
	PrivateKey secret.String
	// Subject names the sender: a mailto: or https:// address.
	Subject string
	// Allowed reports whether a person with this address may still use the installation. Nil allows
	// everybody.
	Allowed func(email string) bool
	// Logger is slog.Default() when nil.
	Logger *slog.Logger
	// Now is the clock, time.Now when nil.
	Now func() time.Time
	// Client sends to the push services. The default is SafeClient.
	Client webpush.HTTPClient
}

// Service keeps the subscriptions and sends the messages.
type Service struct{ o Options }

// New returns a service.
func New(o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Client == nil {
		o.Client = SafeClient()
	}
	return &Service{o: o}
}

func (s *Service) enabled() bool { return s.o.PublicKey != "" && s.o.PrivateKey != "" }

// PublicKey is the key a browser subscribes with, or empty while push is off.
func (s *Service) PublicKey() string {
	if !s.enabled() {
		return ""
	}
	return s.o.PublicKey
}

// Subscription is what a browser hands over.
type Subscription struct {
	Endpoint, P256dh, Auth, Locale string
}

// decodes reports whether key is base64url of size bytes.
func decodes(key string, size int) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(key, "="))
	return raw, err == nil && len(raw) == size
}

func (sub Subscription) valid() bool {
	u, err := url.Parse(sub.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(sub.Endpoint) > maxEndpoint {
		return false
	}
	point, ok := decodes(sub.P256dh, 65)
	if !ok {
		return false
	}
	if _, err := ecdh.P256().NewPublicKey(point); err != nil {
		return false
	}
	_, ok = decodes(sub.Auth, 16)
	return ok && (sub.Locale == "en-US" || sub.Locale == "de-DE")
}

// Subscribe stores a device of the person and returns its id. The same address again is the same
// device.
func (s *Service) Subscribe(ctx context.Context, userID uuid.UUID, sub Subscription) (uuid.UUID, error) {
	if !s.enabled() || !sub.valid() {
		return uuid.Nil, fault.Invalid
	}
	var id uuid.UUID
	err := db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) (err error) {
		id, err = q.UpsertPushSubscription(ctx, sqlcgen.UpsertPushSubscriptionParams{
			ID: uuid.Must(uuid.NewV7()), UserID: userID, Endpoint: sub.Endpoint,
			P256dh: sub.P256dh, Auth: sub.Auth, Locale: sub.Locale,
		})
		if err != nil {
			return fmt.Errorf("store the subscription: %w", err)
		}
		if err := q.DeleteOldPushSubscriptions(ctx, sqlcgen.DeleteOldPushSubscriptionsParams{UserID: userID, Kept: devicesKept}); err != nil {
			return fmt.Errorf("delete the oldest subscriptions: %w", err)
		}
		return nil
	})
	return id, err
}

// Unsubscribe removes a device of the person.
func (s *Service) Unsubscribe(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		n, err := q.DeletePushSubscription(ctx, sqlcgen.DeletePushSubscriptionParams{UserID: userID, ID: id})
		if err != nil {
			return fmt.Errorf("delete the subscription: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return nil
	})
}

// Run sends the due messages at once and then every 15 minutes, until ctx ends. It returns at once
// while push is off.
func (s *Service) Run(ctx context.Context) {
	if !s.enabled() {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Once(ctx); err != nil && ctx.Err() == nil {
			s.o.Logger.ErrorContext(ctx, "push: sending the notifications failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Once sends what is due to every person with a device. A person who fails does not stop the others.
func (s *Service) Once(ctx context.Context) error {
	if !s.enabled() {
		return nil
	}
	var people []uuid.UUID
	err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) (err error) {
		people, err = q.ListPeopleWithDevices(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("list the people with a device: %w", err)
	}
	var failed []error
	for _, userID := range people {
		if err := s.notify(ctx, userID); err != nil {
			failed = append(failed, fmt.Errorf("notify %s: %w", userID, err))
		}
	}
	return errors.Join(failed...)
}

// notice is one claimed message: what it says, and how to give the claim back.
type notice struct {
	kind    string
	release func(ctx context.Context, q *sqlcgen.Queries) error
}

// claim marks the due messages of a person as sent and returns them with the devices. The mark is
// what keeps two processes from sending the same message.
func (s *Service) claim(ctx context.Context, userID uuid.UUID) (notices []notice, devices []sqlcgen.ListPushSubscriptionsRow, err error) {
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		// A person who is no longer allowed gets nothing from this installation.
		if s.o.Allowed != nil {
			email, err := q.GetUserEmail(ctx, userID)
			if db.IsNoRows(err) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("find the person: %w", err)
			}
			if !s.o.Allowed(email) {
				return nil
			}
		}
		now := s.o.Now().UTC()
		warnUntil := now.Add(consentWarning)
		ending, err := q.ClaimConsentNotices(ctx, sqlcgen.ClaimConsentNoticesParams{UserID: userID, Now: &now, WarnUntil: &warnUntil})
		if err != nil {
			return fmt.Errorf("claim the ending consents: %w", err)
		}
		if len(ending) > 0 {
			notices = append(notices, notice{kind: KindConsentEnding, release: func(ctx context.Context, q *sqlcgen.Queries) error {
				return q.ReleaseConsentNotices(ctx, sqlcgen.ReleaseConsentNoticesParams{UserID: userID, Ids: ending})
			}})
		}
		failing, err := q.ClaimFailureNotices(ctx, sqlcgen.ClaimFailureNoticesParams{UserID: userID, Now: &now, NoSuccessSince: now.Add(-failingFor)})
		if err != nil {
			return fmt.Errorf("claim the failing syncs: %w", err)
		}
		if len(failing) > 0 {
			notices = append(notices, notice{kind: KindSyncFailing, release: func(ctx context.Context, q *sqlcgen.Queries) error {
				return q.ReleaseFailureNotices(ctx, sqlcgen.ReleaseFailureNoticesParams{UserID: userID, Ids: failing})
			}})
		}
		if len(notices) == 0 {
			return nil
		}
		devices, err = q.ListPushSubscriptions(ctx, userID)
		if err != nil {
			return fmt.Errorf("list the devices: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return notices, devices, nil
}

// notify claims what is due for a person and sends it after the transaction. A message that no
// device accepted is due again.
func (s *Service) notify(ctx context.Context, userID uuid.UUID) error {
	notices, devices, err := s.claim(ctx, userID)
	if err != nil {
		return err
	}
	// The writes after a send also run while the server stops: a claim that stays loses a message.
	write := func(fn func(ctx context.Context, q *sqlcgen.Queries) error) error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error { return fn(ctx, q) })
	}
	var failed []error
	for _, n := range notices {
		delivered := false
		var gone []uuid.UUID
		for _, device := range devices {
			switch s.send(ctx, n.kind, device) {
			case sent:
				delivered = true
			case unknown:
				gone = append(gone, device.ID)
			case refused:
			}
		}
		for _, id := range gone {
			err := write(func(ctx context.Context, q *sqlcgen.Queries) error {
				_, err := q.DeletePushSubscription(ctx, sqlcgen.DeletePushSubscriptionParams{UserID: userID, ID: id})
				return err
			})
			if err != nil {
				failed = append(failed, fmt.Errorf("remove a subscription that is gone: %w", err))
			}
		}
		devices = slices.DeleteFunc(devices, func(d sqlcgen.ListPushSubscriptionsRow) bool { return slices.Contains(gone, d.ID) })
		if !delivered {
			if err := write(n.release); err != nil {
				failed = append(failed, fmt.Errorf("release the claim of %s: %w", n.kind, err))
			}
		}
	}
	return errors.Join(failed...)
}

type result int

const (
	refused result = iota
	sent
	// unknown is a subscription that the push service no longer has.
	unknown
)

// send sends one message to one device. The payload names the kind and the language and nothing of
// the person.
func (s *Service) send(ctx context.Context, kind string, device sqlcgen.ListPushSubscriptionsRow) result {
	payload, err := json.Marshal(map[string]string{"kind": kind, "locale": device.Locale})
	if err != nil {
		s.o.Logger.ErrorContext(ctx, "push: encoding the message failed", "subscription_id", device.ID)
		return refused
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: device.Endpoint, Keys: webpush.Keys{Auth: device.Auth, P256dh: device.P256dh},
	}, &webpush.Options{
		HTTPClient: s.o.Client,
		// The library puts mailto: before every subject that is no https address.
		Subscriber:     strings.TrimPrefix(s.o.Subject, "mailto:"),
		VAPIDPublicKey: s.o.PublicKey, VAPIDPrivateKey: s.o.PrivateKey.Reveal(),
		TTL: int(timeToLive / time.Second),
	})
	if err != nil {
		// The error of the client holds the address of the device, so it is not logged.
		s.o.Logger.WarnContext(ctx, "push: the request failed", "subscription_id", device.ID)
		return refused
	}
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return sent
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		return unknown
	default:
		s.o.Logger.WarnContext(ctx, "push: the push service refused", "subscription_id", device.ID, "status", resp.StatusCode)
		return refused
	}
}

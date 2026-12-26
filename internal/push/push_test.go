// SPDX-License-Identifier: Elastic-2.0

package push_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/push"
	"github.com/ostendorf-cloud/cashflut/internal/push/pushtest"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

const bankName = "Secretive Savings Bank"

type setup struct {
	owner, app      *pgxpool.Pool
	service         *push.Service
	server          *pushtest.Server
	log             *bytes.Buffer
	user            uuid.UUID
	public, private string
}

func (s *setup) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.owner.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (s *setup) count(t *testing.T, sql string) (n int) {
	t.Helper()
	if err := s.owner.QueryRow(t.Context(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// options are those of a service whose client trusts the fake push service.
func (s *setup) options() push.Options {
	return push.Options{
		Pool: s.app, PublicKey: s.public, PrivateKey: secret.String(s.private), Subject: "mailto:operator@example.com",
		Logger: slog.New(slog.NewJSONHandler(s.log, nil)), Client: s.server.Client(),
	}
}

// newSetup is a person with one connection whose consent ends in 10 days.
func newSetup(t *testing.T) *setup {
	t.Helper()
	url := dbtest.NewMigrated(t)
	connect := func(u string) *pgxpool.Pool {
		pool, err := pgxpool.New(t.Context(), u)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	s := &setup{owner: connect(url), app: connect(dbtest.AppURL(t, url)), server: pushtest.New(t), log: &bytes.Buffer{}, user: uuid.New()}
	s.public, s.private = pushtest.Keys(t)
	s.service = push.New(s.options())
	application, connection := uuid.New(), uuid.New()
	s.exec(t, `INSERT INTO users (id, issuer, subject, email) VALUES ($1, 'i', 's', 'ada@example.com')`, s.user)
	s.exec(t, `INSERT INTO bank_applications (id, user_id, provider, application_id, private_key, key_id)
		VALUES ($1, $2, 'enablebanking', 'app', 'k', 'k')`, application, s.user)
	s.exec(t, `INSERT INTO bank_connections (id, user_id, bank_application_id, bank_name, bank_country, state, consent_expires_at)
		VALUES ($1, $2, $3, $4, 'DE', 'active', now() + interval '10 days')`, connection, s.user, application, bankName)
	return s
}

func (s *setup) device(t *testing.T, path string) uuid.UUID {
	t.Helper()
	id, err := s.service.Subscribe(t.Context(), s.user, push.Subscription{
		Endpoint: s.server.URL + path, P256dh: s.server.P256dh(), Auth: s.server.Auth(), Locale: "de-DE",
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (s *setup) once(t *testing.T) {
	t.Helper()
	if err := s.service.Once(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}
}

// clean fails when the log holds what it must not.
func (s *setup) clean(t *testing.T) {
	t.Helper()
	for _, secretText := range []string{bankName, s.server.URL, s.private, s.server.Auth(), s.server.P256dh(), "ada@example.com"} {
		if strings.Contains(s.log.String(), secretText) {
			t.Errorf("the log holds %q: %s", secretText, s.log)
		}
	}
}

func TestAMessageIsSentOnce(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.device(t, "/phone")
	s.once(t)
	s.once(t)
	got := s.server.Received()
	if len(got) != 1 || got[0].Payload != `{"kind":"consent_ending","locale":"de-DE"}` {
		t.Fatalf("received %+v, log: %s", got, s.log)
	}
	// The library adds mailto: by itself, so it must not be there twice.
	if got[0].Sender != "mailto:operator@example.com" {
		t.Errorf("sender %q", got[0].Sender)
	}
	s.clean(t)
}

func TestADeviceThatIsGoneIsRemoved(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			s := newSetup(t)
			s.device(t, "/phone")
			s.server.Answer("/phone", status)
			s.once(t)
			if n := s.count(t, "SELECT count(*) FROM push_subscriptions"); n != 0 {
				t.Errorf("%d devices stay", n)
			}
			// Nobody got the message, so it is due again for the next device.
			if n := s.count(t, "SELECT count(*) FROM bank_connections WHERE consent_notified_for IS NOT NULL"); n != 0 {
				t.Error("the claim stays")
			}
		})
	}
}

func TestARefusedMessageIsSentInTheNextRound(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.device(t, "/phone")
	s.server.Answer("/phone", http.StatusServiceUnavailable)
	s.once(t)
	if got := s.server.Received(); len(got) != 0 {
		t.Fatalf("received %+v", got)
	}
	s.server.Answer("/phone", 0)
	s.once(t)
	if got := s.server.Kinds(); !slices.Equal(got, []string{push.KindConsentEnding}) {
		t.Fatalf("received %v, log: %s", got, s.log)
	}
	s.clean(t)
}

func TestOneDeviceIsEnough(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.device(t, "/phone")
	s.device(t, "/laptop")
	s.server.Answer("/phone", http.StatusServiceUnavailable)
	s.once(t)
	s.server.Answer("/phone", 0)
	s.once(t)
	if got := s.server.Received(); len(got) != 1 || got[0].Path != "/laptop" {
		t.Fatalf("received %+v", got)
	}
}

func TestNoPrivateAddressIsReached(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.device(t, "/phone")
	options := s.options()
	options.Client = nil
	if err := push.New(options).Once(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := s.server.Requests(); n != 0 {
		t.Errorf("%d requests to a loopback address", n)
	}
	s.clean(t)
}

func TestAPersonKeepsTheNewestDevices(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	first := s.device(t, "/0")
	if again := s.device(t, "/0"); again != first {
		t.Errorf("the same address is another device: %s and %s", first, again)
	}
	for i := 1; i <= 20; i++ {
		s.device(t, fmt.Sprintf("/%d", i))
	}
	if n := s.count(t, "SELECT count(*) FROM push_subscriptions"); n != 20 {
		t.Errorf("%d devices", n)
	}
	if err := s.service.Unsubscribe(t.Context(), s.user, first); !errors.Is(err, fault.NotFound) {
		t.Errorf("the oldest device: %v", err)
	}
}

func TestSubscribeRefusesWhatCannotBeSentTo(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	good := push.Subscription{Endpoint: "https://push.example.com/a", P256dh: s.server.P256dh(), Auth: s.server.Auth(), Locale: "en-US"}
	for name, change := range map[string]func(*push.Subscription){
		"plain HTTP":       func(x *push.Subscription) { x.Endpoint = "http://push.example.com/a" },
		"no host":          func(x *push.Subscription) { x.Endpoint = "https:///a" },
		"a long address":   func(x *push.Subscription) { x.Endpoint += strings.Repeat("a", 2000) },
		"a short key":      func(x *push.Subscription) { x.P256dh = x.Auth },
		"a short secret":   func(x *push.Subscription) { x.Auth = "AAAA" },
		"another language": func(x *push.Subscription) { x.Locale = "fr-FR" },
	} {
		bad := good
		change(&bad)
		if _, err := s.service.Subscribe(t.Context(), s.user, bad); !errors.Is(err, fault.Invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	off := push.New(push.Options{Pool: s.app})
	if _, err := off.Subscribe(t.Context(), s.user, good); !errors.Is(err, fault.Invalid) {
		t.Errorf("push off: %v", err)
	}
}

// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/api/gen"
	"github.com/ostendorf-cloud/fintrack/internal/bankstub"
	"github.com/ostendorf-cloud/fintrack/internal/push"
	"github.com/ostendorf-cloud/fintrack/internal/push/pushtest"
	"github.com/ostendorf-cloud/fintrack/internal/secret"
)

// withPush switches push on against a fake push service. It returns the service and the options, so
// a test can change who is allowed.
func (f *fixture) withPush(t *testing.T) (*pushtest.Server, push.Options) {
	t.Helper()
	server := pushtest.New(t)
	public, private := pushtest.Keys(t)
	options := push.Options{
		Pool: f.pool, PublicKey: public, PrivateKey: secret.String(private), Subject: "mailto:operator@example.com",
		Logger: f.logger, Now: f.clock.Now, Client: server.Client(),
	}
	f.push = push.New(options)
	f.handler = f.build(f.connections, ada, grace, eve)
	return server, options
}

func subscription(server *pushtest.Server, path string) map[string]any {
	return map[string]any{
		"endpoint": server.URL + path, "locale": "en-US",
		"keys": map[string]any{"p256dh": server.P256dh(), "auth": server.Auth()},
	}
}

func (f *fixture) notify(t *testing.T, service *push.Service) {
	t.Helper()
	if err := service.Once(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}
}

func TestPushRoutes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	other := f.signIn(t, grace)

	var config gen.PushConfig
	p.get("/v1/push/config", &config)
	if config.PublicKey != nil {
		t.Errorf("a key while push is off: %v", *config.PublicKey)
	}
	server, options := f.withPush(t)
	p.get("/v1/push/config", &config)
	if config.PublicKey == nil || *config.PublicKey != options.PublicKey {
		t.Errorf("config %+v", config)
	}

	var first, again gen.PushSubscription
	p.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/a"), http.StatusCreated, &first)
	p.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/a"), http.StatusCreated, &again)
	if first.Id != again.Id {
		t.Errorf("two devices for one address: %s and %s", first.Id, again.Id)
	}
	bad := subscription(server, "/b")
	bad["keys"] = map[string]any{"p256dh": "AAAA", "auth": server.Auth()}
	p.refused(http.MethodPost, "/v1/push/subscriptions", bad, http.StatusBadRequest, "invalid_request")

	other.refused(http.MethodDelete, "/v1/push/subscriptions/"+first.Id.String(), nil, http.StatusNotFound, "not_found")
	p.do(http.MethodDelete, "/v1/push/subscriptions/"+first.Id.String(), nil, http.StatusNoContent, nil)
	p.refused(http.MethodDelete, "/v1/push/subscriptions/"+first.Id.String(), nil, http.StatusNotFound, "not_found")

	p.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/a"), http.StatusCreated, nil)
	other.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/other"), http.StatusCreated, nil)
	p.do(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	if n := f.count(t, "SELECT count(*) FROM push_subscriptions"); n != 1 {
		t.Errorf("%d devices after one person deleted the account", n)
	}
	p = other

	f.push = push.New(push.Options{Pool: f.pool, Logger: f.logger})
	f.handler = f.build(f.connections, ada, grace, eve)
	p.refused(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/a"), http.StatusBadRequest, "invalid_request")
}

func TestAnEndingConsentIsAnnouncedOnceAndAgainAfterARenewal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	server, options := f.withPush(t)
	p.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/a"), http.StatusCreated, nil)

	// The stub gives a consent of 180 days.
	f.notify(t, f.push)
	f.exec(t, "UPDATE bank_connections SET consent_expires_at = now() + interval '13 days'")
	f.notify(t, f.push)
	f.notify(t, f.push)
	if got := server.Kinds(); !slices.Equal(got, []string{push.KindConsentEnding}) {
		t.Fatalf("received %v, log: %s", got, f.log)
	}

	if got := p.callback(p.authorize(id)); got != "connected" {
		t.Fatal(got)
	}
	f.notify(t, f.push)
	f.clock.Advance(167 * 24 * time.Hour)
	f.notify(t, f.push)
	f.notify(t, f.push)
	if got := server.Kinds(); len(got) != 2 {
		t.Fatalf("received %v after the renewal, log: %s", got, f.log)
	}

	// Somebody who is no longer allowed gets nothing.
	f.exec(t, "UPDATE bank_connections SET consent_notified_for = NULL")
	options.Allowed = func(email string) bool { return email != ada }
	f.notify(t, push.New(options))
	if got := server.Kinds(); len(got) != 2 {
		t.Fatalf("received %v by a person who is not allowed", got)
	}
	for _, text := range []string{bankstub.BankName, server.URL, server.Auth()} {
		if strings.Contains(f.log.String(), text) {
			t.Errorf("the log holds %q", text)
		}
		for _, m := range server.Received() {
			if strings.Contains(m.Payload, text) {
				t.Errorf("the message holds %q", text)
			}
		}
	}
}

func TestAFailingSyncIsAnnouncedOncePerStreak(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	server, _ := f.withPush(t)
	p.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/a"), http.StatusCreated, nil)

	// dayPasses moves the runs and the last success a day back.
	dayPasses := func() {
		f.hoursPass(t, 25)
		f.exec(t, "UPDATE bank_connections SET last_synced_at = last_synced_at - interval '25 hours'")
	}
	fail := func(times int) {
		f.bank.FailPage(2)
		for range times {
			syncNow(p, id)
		}
		f.bank.FailPage(0)
	}
	want := func(n int) {
		t.Helper()
		f.notify(t, f.push)
		f.notify(t, f.push)
		if got := server.Kinds(); len(got) != n || (n > 0 && got[0] != push.KindSyncFailing) {
			t.Fatalf("received %v, want %d, log: %s", got, n, f.log)
		}
	}

	fail(3)
	// The last success is recent.
	want(0)
	dayPasses()
	want(1)

	syncNow(p, id)
	dayPasses()
	fail(2)
	dayPasses()
	// Two failures after a success are not enough.
	want(1)
	fail(1)
	want(2)
}

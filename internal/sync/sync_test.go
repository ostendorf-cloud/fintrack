// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package sync_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/provider/mock"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/memstore"
	"github.com/ostendorf-cloud/fintrack/internal/sync"
)

var start = time.Date(2026, time.December, 6, 12, 0, 0, 0, time.UTC)

// env wires a service to an in memory store with a movable clock.
type env struct {
	store    *memstore.Store
	svc      *sync.Service
	tenant   uuid.UUID
	now      time.Time
	provider func(storage.Connection) (provider.Provider, error)
}

func newEnv(t *testing.T) *env {
	t.Helper()

	e := &env{store: memstore.New(), tenant: uuid.New(), now: start}
	e.provider = func(storage.Connection) (provider.Provider, error) {
		return mock.New(mock.Options{Now: func() time.Time { return e.now }}), nil
	}

	clock := func() time.Time { return e.now }
	factory := func(c storage.Connection) (provider.Provider, error) {
		if c.Kind != storage.KindMock && c.Kind != storage.KindEnableBanking {
			return nil, sync.ErrNotSyncable
		}

		return e.provider(c)
	}

	e.svc = sync.New(e.store, factory, slog.New(slog.DiscardHandler), clock)

	return e
}

func (e *env) connection(t *testing.T, kind storage.ConnectionKind) storage.Connection {
	t.Helper()

	var c storage.Connection

	err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
		var err error

		c, err = e.store.Connections().Create(ctx, storage.Connection{Kind: kind, Name: "Demo"})

		return err
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	return c
}

// runOnce reserves and runs one sync and returns the run error.
func (e *env) runOnce(t *testing.T, c storage.Connection) error {
	t.Helper()

	conn, run, err := e.svc.Reserve(context.Background(), e.tenant, c.ID)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}

	return e.svc.Run(context.Background(), e.tenant, conn, run)
}

func (e *env) transactions(t *testing.T) []storage.Transaction {
	t.Helper()

	var rows []storage.Transaction

	err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
		var err error

		rows, err = e.store.Transactions().List(ctx, storage.TransactionFilter{})

		return err
	})
	if err != nil {
		t.Fatalf("list transactions: %v", err)
	}

	return rows
}

func (e *env) get(t *testing.T, id uuid.UUID) storage.Connection {
	t.Helper()

	var c storage.Connection

	err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
		var err error

		c, err = e.store.Connections().Get(ctx, id)

		return err
	})
	if err != nil {
		t.Fatalf("get connection: %v", err)
	}

	return c
}

func TestService_syncIsIdempotent(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	c := e.connection(t, storage.KindMock)

	if err := e.runOnce(t, c); err != nil {
		t.Fatalf("first run: %v", err)
	}

	first := e.transactions(t)
	if len(first) == 0 {
		t.Fatal("the first run stored no transaction")
	}

	e.now = e.now.Add(time.Hour)

	if err := e.runOnce(t, c); err != nil {
		t.Fatalf("second run: %v", err)
	}

	second := e.transactions(t)
	if len(second) != len(first) {
		t.Fatalf("rows after the second run = %d, want %d", len(second), len(first))
	}

	seen := map[string]bool{}

	for _, r := range second {
		key := r.AccountID.String() + "/" + r.ExternalID
		if seen[key] {
			t.Errorf("%s stored twice", key)
		}

		seen[key] = true

		if len(e.store.Raw(r.ID)) == 0 {
			t.Errorf("%s has no raw payload", key)
		}
	}
}

func TestService_secondRunStoresNothingNew(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	c := e.connection(t, storage.KindMock)

	conn, run, err := e.svc.Reserve(context.Background(), e.tenant, c.ID)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}

	if err := e.svc.Run(context.Background(), e.tenant, conn, run); err != nil {
		t.Fatalf("Run: %v", err)
	}

	got, ok := e.store.RunResult(e.tenant, run.ID)
	if !ok || got.Inserted == 0 || got.Status != storage.RunSucceeded {
		t.Fatalf("first result = %+v, %v", got, ok)
	}

	conn, run, err = e.svc.Reserve(context.Background(), e.tenant, c.ID)
	if err != nil {
		t.Fatalf("second Reserve: %v", err)
	}

	if err := e.svc.Run(context.Background(), e.tenant, conn, run); err != nil {
		t.Fatalf("second Run: %v", err)
	}

	got, _ = e.store.RunResult(e.tenant, run.ID)
	if got.Inserted != 0 || got.Updated != 0 {
		t.Errorf("second result = %+v, want nothing inserted or updated", got)
	}
}

func TestService_cursorResume(t *testing.T) {
	t.Parallel()

	reference := newEnv(t)
	if err := reference.runOnce(t, reference.connection(t, storage.KindMock)); err != nil {
		t.Fatalf("reference run: %v", err)
	}

	want := len(reference.transactions(t))

	e := newEnv(t)
	c := e.connection(t, storage.KindMock)
	boom := errors.New("bank unreachable")

	// The first run gets one page and then fails.
	e.provider = func(storage.Connection) (provider.Provider, error) {
		return mock.New(mock.Options{Now: func() time.Time { return e.now }, Err: boom, FailAfter: 1}), nil
	}

	if err := e.runOnce(t, c); !errors.Is(err, boom) {
		t.Fatalf("first run error = %v, want the provider error", err)
	}

	partial := len(e.transactions(t))
	if partial == 0 || partial >= want {
		t.Fatalf("rows after the failed run = %d, want between 1 and %d", partial, want-1)
	}

	if got := e.get(t, c.ID).Status; got != storage.StatusError {
		t.Errorf("status after a failure = %q, want %q", got, storage.StatusError)
	}

	// The second run resumes from the stored cursor.
	e.provider = func(storage.Connection) (provider.Provider, error) {
		return mock.New(mock.Options{Now: func() time.Time { return e.now }}), nil
	}

	if err := e.runOnce(t, c); err != nil {
		t.Fatalf("second run: %v", err)
	}

	if got := len(e.transactions(t)); got != want {
		t.Errorf("rows after the resumed run = %d, want %d", got, want)
	}

	if got := e.get(t, c.ID).Status; got != storage.StatusActive {
		t.Errorf("status after success = %q, want %q", got, storage.StatusActive)
	}
}

func TestService_consentExpiry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		expires    time.Time
		wantStatus string
		wantErr    error
		wantRows   bool
	}{
		{"far in the future", start.AddDate(0, 0, 60), storage.StatusActive, nil, true},
		{"within two weeks", start.AddDate(0, 0, 10), storage.StatusExpiring, nil, true},
		{"in the past", start.AddDate(0, 0, -1), storage.StatusExpired, provider.ErrConsentExpired, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEnv(t)
			c := e.connection(t, storage.KindMock)

			e.provider = func(storage.Connection) (provider.Provider, error) {
				return mock.New(mock.Options{Now: func() time.Time { return e.now }, ConsentExpiresAt: tt.expires}), nil
			}

			if err := e.runOnce(t, c); !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}

			got := e.get(t, c.ID)
			if got.Status != tt.wantStatus {
				t.Errorf("status = %q, want %q", got.Status, tt.wantStatus)
			}

			if !got.ConsentExpiresAt.Equal(tt.expires) {
				t.Errorf("consent expiry = %v, want %v", got.ConsentExpiresAt, tt.expires)
			}

			if rows := len(e.transactions(t)) > 0; rows != tt.wantRows {
				t.Errorf("rows stored = %v, want %v", rows, tt.wantRows)
			}
		})
	}
}

func TestService_consentExpiredDuringSync(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	c := e.connection(t, storage.KindMock)

	e.provider = func(storage.Connection) (provider.Provider, error) {
		return mock.New(mock.Options{Now: func() time.Time { return e.now }, Err: provider.ErrConsentExpired}), nil
	}

	if err := e.runOnce(t, c); !errors.Is(err, provider.ErrConsentExpired) {
		t.Fatalf("error = %v, want ErrConsentExpired", err)
	}

	if got := e.get(t, c.ID).Status; got != storage.StatusExpired {
		t.Errorf("status = %q, want %q", got, storage.StatusExpired)
	}
}

func TestService_reserveLimits(t *testing.T) {
	t.Parallel()

	t.Run("fifth call within 24 hours is limited", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)

		for i := range sync.MaxRuns {
			if err := e.runOnce(t, c); err != nil {
				t.Fatalf("run %d: %v", i, err)
			}

			e.now = e.now.Add(time.Hour)
		}

		_, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID)

		var limited *sync.RateLimitError
		if !errors.As(err, &limited) {
			t.Fatalf("error = %v, want a RateLimitError", err)
		}

		// The first run started four hours ago, so its slot frees in 20 hours.
		if want := 20 * time.Hour; limited.RetryAfter != want {
			t.Errorf("RetryAfter = %v, want %v", limited.RetryAfter, want)
		}

		e.now = e.now.Add(limited.RetryAfter)

		if err := e.runOnce(t, c); err != nil {
			t.Errorf("run after the wait: %v", err)
		}
	})

	t.Run("a running run blocks the next call", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)

		if _, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID); err != nil {
			t.Fatalf("first Reserve: %v", err)
		}

		if _, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID); !errors.Is(err, sync.ErrBusy) {
			t.Fatalf("second Reserve error = %v, want ErrBusy", err)
		}

		// A crash leaves a run in the running state. After a while it is ignored.
		e.now = e.now.Add(20 * time.Minute)

		if _, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID); err != nil {
			t.Errorf("Reserve after the stale window: %v", err)
		}
	})

	t.Run("a kind without a provider burns no call", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindManual)

		for range sync.MaxRuns + 1 {
			if _, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID); !errors.Is(err, sync.ErrNotSyncable) {
				t.Fatalf("error = %v, want ErrNotSyncable", err)
			}
		}
	})

	t.Run("an unknown connection is not found", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)

		if _, _, err := e.svc.Reserve(context.Background(), e.tenant, uuid.New()); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("error = %v, want ErrNotFound", err)
		}
	})

	t.Run("another tenant's connection is not found", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)

		if _, _, err := e.svc.Reserve(context.Background(), uuid.New(), c.ID); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("error = %v, want ErrNotFound", err)
		}
	})
}

func TestService_reserveHonoursTheProviderHint(t *testing.T) {
	t.Parallel()

	setHint := func(t *testing.T, e *env, c storage.Connection, until time.Time) {
		t.Helper()

		err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
			_, err := e.store.Connections().SetRetryNotBefore(ctx, c.ID, until)

			return err
		})
		if err != nil {
			t.Fatalf("SetRetryNotBefore: %v", err)
		}
	}

	t.Run("a hint in the future limits a free window", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)
		setHint(t, e, c, e.now.Add(90*time.Second))

		_, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID)

		var limited *sync.RateLimitError
		if !errors.As(err, &limited) {
			t.Fatalf("error = %v, want a RateLimitError", err)
		}

		if want := 90 * time.Second; limited.RetryAfter != want {
			t.Errorf("RetryAfter = %v, want %v", limited.RetryAfter, want)
		}

		e.now = e.now.Add(90 * time.Second)

		if err := e.runOnce(t, c); err != nil {
			t.Errorf("run once the hint passed: %v", err)
		}
	})

	t.Run("a hint in the past is ignored", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)
		setHint(t, e, c, e.now.Add(-time.Minute))

		if err := e.runOnce(t, c); err != nil {
			t.Errorf("run with a lapsed hint: %v", err)
		}
	})

	t.Run("the later of hint and window wins", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)

		for i := range sync.MaxRuns {
			if err := e.runOnce(t, c); err != nil {
				t.Fatalf("run %d: %v", i, err)
			}
		}

		// The window frees a slot in 24 hours.
		setHint(t, e, c, e.now.Add(30*time.Hour))

		_, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID)

		var limited *sync.RateLimitError
		if !errors.As(err, &limited) {
			t.Fatalf("error = %v, want a RateLimitError", err)
		}

		if want := 30 * time.Hour; limited.RetryAfter != want {
			t.Errorf("RetryAfter = %v, want %v", limited.RetryAfter, want)
		}
	})

	t.Run("a rate limited run stores the hint", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)
		rate := &provider.RateLimitedError{RetryAfter: 90 * time.Second}
		e.provider = func(storage.Connection) (provider.Provider, error) {
			return flaky{page2Err: rate}, nil
		}

		if err := e.runOnce(t, c); !errors.Is(err, rate) {
			t.Fatalf("run error = %v, want the rate limit", err)
		}

		if got, want := e.get(t, c.ID).RetryNotBefore, e.now.Add(90*time.Second); !got.Equal(want) {
			t.Errorf("RetryNotBefore = %v, want %v", got, want)
		}

		_, _, err := e.svc.Reserve(context.Background(), e.tenant, c.ID)

		var limited *sync.RateLimitError
		if !errors.As(err, &limited) || limited.RetryAfter != 90*time.Second {
			t.Errorf("Reserve error = %v, want a RateLimitError of 90s", err)
		}
	})
}

// scripted is a provider whose transaction pages a test writes.
type scripted struct {
	pages func(cursor string) (provider.Page, error)
}

func (scripted) Accounts(context.Context) ([]provider.Account, error) {
	return []provider.Account{{ExternalID: "acc-1", Name: "Giro", Currency: "EUR", Kind: provider.Checking}}, nil
}

func (scripted) Balances(context.Context, string) ([]provider.Balance, error) {
	return []provider.Balance{{Amount: money.MustParse("10.00"), Currency: "EUR", AsOf: start}}, nil
}

func (s scripted) Transactions(_ context.Context, _, cursor string) (provider.Page, error) {
	return s.pages(cursor)
}

func (scripted) ConsentExpiry(context.Context) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func TestService_cursorMustAdvance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		pages func(string) (provider.Page, error)
	}{
		{"same cursor again", func(string) (provider.Page, error) {
			return provider.Page{NextCursor: "c1", More: true}, nil
		}},
		{"no cursor at all", func(string) (provider.Page, error) {
			return provider.Page{More: true}, nil
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEnv(t)
			c := e.connection(t, storage.KindMock)
			e.provider = func(storage.Connection) (provider.Provider, error) { return scripted{pages: tt.pages}, nil }

			if err := e.runOnce(t, c); !errors.Is(err, sync.ErrStalledCursor) {
				t.Fatalf("error = %v, want ErrStalledCursor", err)
			}
		})
	}
}

func TestService_rowsKeepTheirFieldsAndUpdate(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	c := e.connection(t, storage.KindMock)
	status := provider.Pending

	e.provider = func(storage.Connection) (provider.Provider, error) {
		return scripted{pages: func(string) (provider.Page, error) {
			return provider.Page{Transactions: []provider.Transaction{{
				ExternalID: "tx-1", Status: status, Amount: money.MustParse("-4.20"), Creditor: "Corner Shop",
				BookingDate: start, Raw: []byte(`{"id":"tx-1"}`),
			}}}, nil
		}}, nil
	}

	if err := e.runOnce(t, c); err != nil {
		t.Fatalf("first run: %v", err)
	}

	e.now = e.now.Add(time.Hour)
	status = provider.Booked

	if err := e.runOnce(t, c); err != nil {
		t.Fatalf("second run: %v", err)
	}

	rows := e.transactions(t)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}

	if rows[0].Status != string(provider.Booked) {
		t.Errorf("status = %q, want booked", rows[0].Status)
	}

	if rows[0].Currency != "EUR" {
		t.Errorf("currency = %q, want the account currency", rows[0].Currency)
	}

	if got := string(e.store.Raw(rows[0].ID)); got != `{"id":"tx-1"}` {
		t.Errorf("raw = %q", got)
	}
}

func TestService_startRunsInTheBackground(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	c := e.connection(t, storage.KindMock)

	if _, err := e.svc.Start(context.Background(), e.tenant, c.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := e.svc.Wait(ctx); err != nil {
		t.Fatalf("Wait: %v", err)
	}

	if got := e.get(t, c.ID); got.LastSyncedAt.IsZero() || got.Status != storage.StatusActive {
		t.Errorf("connection after the run = %+v", got)
	}

	if len(e.transactions(t)) == 0 {
		t.Error("the background run stored no transaction")
	}
}

// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package sync_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/provider/enablebanking"
	"github.com/ostendorf-cloud/fintrack/internal/sealedsession"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/memstore"
	"github.com/ostendorf-cloud/fintrack/internal/sync"
)

// flaky is a provider with one page of rows and a failure a test places.
type flaky struct {
	consentErr  error
	accountsErr error
	// page2Err fails the second transactions call, after page one is stored.
	page2Err error
	balances []provider.Balance
}

func (f flaky) Accounts(context.Context) ([]provider.Account, error) {
	if f.accountsErr != nil {
		return nil, f.accountsErr
	}

	return []provider.Account{{ExternalID: "acc-1", Name: "Giro", Currency: "EUR", Kind: provider.Checking}}, nil
}

func (f flaky) Balances(context.Context, string) ([]provider.Balance, error) {
	return f.balances, nil
}

func (f flaky) Transactions(_ context.Context, _, cursor string) (provider.Page, error) {
	if cursor == "" {
		return provider.Page{
			Transactions: []provider.Transaction{{
				ExternalID: "t1", Status: provider.Booked, Amount: money.MustParse("-1.00"), Currency: "EUR",
				BookingDate: start, Raw: []byte(`{}`),
			}},
			NextCursor: "c1", More: true,
		}, nil
	}

	return provider.Page{}, f.page2Err
}

func (f flaky) ConsentExpiry(context.Context) (time.Time, bool, error) {
	return time.Time{}, false, f.consentErr
}

// runResult reserves and runs once and returns the run error and the result
// written on the run.
func (e *env) runResult(t *testing.T, c storage.Connection) (storage.SyncRunResult, error) {
	t.Helper()

	conn, run, err := e.svc.Reserve(context.Background(), e.tenant, c.ID)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}

	runErr := e.svc.Run(context.Background(), e.tenant, conn, run)

	res, ok := e.store.RunResult(e.tenant, run.ID)
	if !ok {
		t.Fatal("run has no result")
	}

	return res, runErr
}

func TestService_providerStopsTheRun(t *testing.T) {
	t.Parallel()

	rate := &provider.RateLimitedError{RetryAfter: 90 * time.Second}

	tests := []struct {
		name       string
		prov       flaky
		wantErr    error
		wantStatus string
		wantCode   string
		wantRows   int
	}{
		{
			name:       "rate limited after the first page",
			prov:       flaky{page2Err: rate},
			wantErr:    rate,
			wantStatus: storage.StatusActive,
			wantCode:   sync.CodeRateLimited,
			wantRows:   1,
		},
		{
			name:       "rate limited reading the consent",
			prov:       flaky{consentErr: rate},
			wantErr:    rate,
			wantStatus: storage.StatusActive,
			wantCode:   sync.CodeRateLimited,
		},
		{
			name:       "session not authorised",
			prov:       flaky{accountsErr: enablebanking.ErrSessionNotAuthorised},
			wantErr:    enablebanking.ErrSessionNotAuthorised,
			wantStatus: storage.StatusExpired,
			wantCode:   sync.CodeConsentExpired,
		},
		{
			name:       "session not authorised reading the consent",
			prov:       flaky{consentErr: enablebanking.ErrSessionNotAuthorised},
			wantErr:    enablebanking.ErrSessionNotAuthorised,
			wantStatus: storage.StatusExpired,
			wantCode:   sync.CodeConsentExpired,
		},
		{
			name:       "other provider failure",
			prov:       flaky{page2Err: errors.New("boom")},
			wantStatus: storage.StatusError,
			wantCode:   sync.CodeProvider,
			wantRows:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEnv(t)
			c := e.connection(t, storage.KindMock)
			e.provider = func(storage.Connection) (provider.Provider, error) { return tt.prov, nil }

			res, err := e.runResult(t, c)
			if err == nil {
				t.Fatal("run succeeded, want an error")
			}

			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want %v", err, tt.wantErr)
			}

			var limited *provider.RateLimitedError
			wantLimit := tt.wantCode == sync.CodeRateLimited
			if gotLimit := errors.As(err, &limited); gotLimit != wantLimit {
				t.Errorf("rate limit in error = %v, want %v", gotLimit, wantLimit)
			}

			if wantLimit && limited.RetryAfter != rate.RetryAfter {
				t.Errorf("retry after = %v, want %v", limited.RetryAfter, rate.RetryAfter)
			}

			if got := e.get(t, c.ID).Status; got != tt.wantStatus {
				t.Errorf("connection status = %q, want %q", got, tt.wantStatus)
			}

			if res.Status != storage.RunFailed || res.ErrorCode != tt.wantCode {
				t.Errorf("run = %q/%q, want %q/%q", res.Status, res.ErrorCode, storage.RunFailed, tt.wantCode)
			}

			if got := len(e.transactions(t)); got != tt.wantRows {
				t.Errorf("rows kept = %d, want %d", got, tt.wantRows)
			}
		})
	}
}

func TestService_rateLimitKeepsTheCursor(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	c := e.connection(t, storage.KindMock)
	e.provider = func(storage.Connection) (provider.Provider, error) {
		return flaky{page2Err: &provider.RateLimitedError{RetryAfter: time.Minute}}, nil
	}

	if _, err := e.runResult(t, c); err == nil {
		t.Fatal("run succeeded, want a rate limit")
	}

	var cursor string

	err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
		accs, err := e.store.Accounts().ListByConnection(ctx, c.ID)
		if err != nil || len(accs) != 1 {
			t.Fatalf("accounts = %d, err %v", len(accs), err)
		}

		cursor = accs[0].SyncCursor

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if cursor != "c1" {
		t.Errorf("cursor = %q, want the stored page cursor c1", cursor)
	}
}

func TestService_balanceDate(t *testing.T) {
	t.Parallel()

	dated := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	today := time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		asOf time.Time
		want time.Time
	}{
		{"provider date is kept", dated, dated},
		{"zero date takes the day of the sync", time.Time{}, today},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEnv(t)
			c := e.connection(t, storage.KindMock)
			e.provider = func(storage.Connection) (provider.Provider, error) {
				return flaky{balances: []provider.Balance{{Amount: money.MustParse("5.00"), Currency: "EUR", AsOf: tt.asOf}}}, nil
			}

			// Page two ends the run without an error.
			if err := e.runOnce(t, c); err != nil {
				t.Fatalf("run: %v", err)
			}

			var got []storage.Balance

			err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
				accs, err := e.store.Accounts().ListByConnection(ctx, c.ID)
				if err != nil || len(accs) != 1 {
					t.Fatalf("accounts = %d, err %v", len(accs), err)
				}

				got, err = e.store.Balances().List(ctx, accs[0].ID, time.Time{}, time.Time{})

				return err
			})
			if err != nil {
				t.Fatal(err)
			}

			if len(got) != 1 || !got[0].AsOf.Equal(tt.want) {
				t.Fatalf("balances = %+v, want one as of %v", got, tt.want)
			}
		})
	}
}

// fakeBank is the Enable Banking client. It records the session id it gets and
// answers every session call with err.
type fakeBank struct {
	err      error
	sessions []string
}

func (f *fakeBank) GetSession(_ context.Context, id string) (*eb.Session, error) {
	f.sessions = append(f.sessions, id)

	return nil, f.err
}

func (*fakeBank) GetAccountDetails(context.Context, string) (*eb.AccountDetails, error) {
	return nil, errors.New("unused")
}

func (*fakeBank) GetBalances(context.Context, string) ([]eb.Balance, error) {
	return nil, errors.New("unused")
}

func (*fakeBank) GetTransactions(context.Context, eb.TransactionsRequest) (*eb.TransactionsPage, error) {
	return nil, errors.New("unused")
}

const secretSession = "fake-session-id-for-tests"

var sessionKey = bytes.Repeat([]byte{7}, sealedsession.KeyBytes)

// bankConn stores an enablebanking connection. A granted one carries a sealed
// session id.
func bankConn(t *testing.T, store *memstore.Store, tenant uuid.UUID, grant bool) storage.Connection {
	t.Helper()

	var c storage.Connection

	err := store.WithTenant(context.Background(), tenant, func(ctx context.Context) error {
		var err error

		c, err = store.Connections().Create(ctx, storage.Connection{Kind: storage.KindEnableBanking, Name: "Bank"})
		if err != nil || !grant {
			return err
		}

		sealed, err := sealedsession.Seal(sessionKey, sealedsession.ConnectionAAD(c.ID), []byte(secretSession))
		if err != nil {
			return err
		}

		c, err = store.Connections().CompleteAuthorisation(ctx, c.ID, sealed, start.AddDate(0, 3, 0))

		return err
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	return c
}

func TestEnableBankingFactory(t *testing.T) {
	t.Parallel()

	store := memstore.New()
	tenant := uuid.New()
	granted := bankConn(t, store, tenant, true)
	pending := bankConn(t, store, tenant, false)

	otherKey := bytes.Repeat([]byte{9}, sealedsession.KeyBytes)

	moved := granted
	moved.ID = uuid.New()

	noSession := granted
	noSession.ProviderSession = nil

	tests := []struct {
		name    string
		conn    storage.Connection
		key     []byte
		wantErr error
		wantNil bool
	}{
		{"granted consent", granted, sessionKey, nil, false},
		{"pending connection", pending, sessionKey, sync.ErrNotSyncable, true},
		{"active without a sealed session", noSession, sessionKey, sync.ErrNotSyncable, true},
		{"mock kind", storage.Connection{Kind: storage.KindMock}, sessionKey, nil, false},
		{"kind without a provider", storage.Connection{Kind: storage.KindPayPal}, sessionKey, sync.ErrNotSyncable, true},
		{"wrong key", granted, otherKey, sealedsession.ErrOpen, true},
		{"session copied to another connection", moved, sessionKey, sealedsession.ErrOpen, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bank := &fakeBank{err: errors.New("stop")}
			p, err := sync.EnableBankingFactory(bank, tt.key, func() time.Time { return start })(tt.conn)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}

			if (p == nil) != tt.wantNil {
				t.Fatalf("provider nil = %v, want %v", p == nil, tt.wantNil)
			}

			if err != nil && strings.Contains(err.Error(), secretSession) {
				t.Error("the error text holds the session id")
			}
		})
	}
}

func TestEnableBankingFactory_usesTheStoredSession(t *testing.T) {
	t.Parallel()

	store := memstore.New()
	conn := bankConn(t, store, uuid.New(), true)
	bank := &fakeBank{err: errors.New("stop")}

	p, err := sync.EnableBankingFactory(bank, sessionKey, time.Now)(conn)
	if err != nil {
		t.Fatalf("factory: %v", err)
	}

	_, _, _ = p.ConsentExpiry(context.Background())

	if len(bank.sessions) != 1 || bank.sessions[0] != secretSession {
		t.Fatalf("client got sessions %q, want the opened session id once", bank.sessions)
	}
}

func TestService_pendingConnectionIsNotSyncable(t *testing.T) {
	t.Parallel()

	store := memstore.New()
	tenant := uuid.New()
	conn := bankConn(t, store, tenant, false)
	svc := sync.New(store, sync.EnableBankingFactory(&fakeBank{}, sessionKey, nil), slog.New(slog.DiscardHandler), nil)

	_, err := svc.Start(context.Background(), tenant, conn.ID)
	if !errors.Is(err, sync.ErrNotSyncable) {
		t.Fatalf("error = %v, want ErrNotSyncable", err)
	}
}

func TestService_logsHoldNoSessionID(t *testing.T) {
	t.Parallel()

	store := memstore.New()
	tenant := uuid.New()
	conn := bankConn(t, store, tenant, true)
	bank := &fakeBank{err: eb.ErrRateLimited}

	var logs bytes.Buffer

	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc := sync.New(store, sync.EnableBankingFactory(bank, sessionKey, func() time.Time { return start }), logger, func() time.Time { return start })

	if _, err := svc.Start(context.Background(), tenant, conn.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if err := svc.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}

	if len(bank.sessions) == 0 {
		t.Fatal("the client was never called")
	}

	if !strings.Contains(logs.String(), "sync failed") {
		t.Fatalf("log has no failure line: %q", logs.String())
	}

	if strings.Contains(logs.String(), secretSession) {
		t.Error("the log holds the session id")
	}

	var got storage.Connection

	err := store.WithTenant(context.Background(), tenant, func(ctx context.Context) error {
		var err error

		got, err = store.Connections().Get(ctx, conn.ID)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != storage.StatusActive {
		t.Errorf("status after a rate limit = %q, want %q", got.Status, storage.StatusActive)
	}
}

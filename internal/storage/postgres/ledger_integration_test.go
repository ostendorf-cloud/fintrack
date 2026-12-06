//go:build integration

// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}

	return t
}

// ledgerFixture creates a mock connection with one account in a tenant.
func (e env) ledgerFixture(t *testing.T, tenantID uuid.UUID) (storage.Connection, storage.Account) {
	t.Helper()

	var (
		conn storage.Connection
		acc  storage.Account
	)

	err := e.store.WithTenant(context.Background(), tenantID, func(ctx context.Context) error {
		var err error

		conn, err = e.store.Connections().Create(ctx, storage.Connection{Kind: storage.KindMock, Name: "Demo bank"})
		if err != nil {
			return err
		}

		acc, err = e.store.Accounts().Create(ctx, storage.Account{
			ConnectionID: conn.ID, ExternalID: "ext-1", Name: "Giro", Currency: "EUR", Kind: "checking",
		})

		return err
	})
	if err != nil {
		t.Fatalf("ledger fixture: %v", err)
	}

	return conn, acc
}

func TestTransactions_upsertProviderStoresEachRowOnce(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()
	tenant, _ := e.seedTenant(t)
	_, acc := e.ledgerFixture(t, tenant.ID)

	row := storage.Transaction{
		AccountID: acc.ID, ExternalID: "tx-1", Status: "pending", Amount: money.MustParse("-12.50"),
		Currency: "EUR", Creditor: "Corner Shop", BookingDate: day("2026-12-01"), Raw: []byte(`{"id":"tx-1"}`),
	}

	tests := []struct {
		name   string
		change func(storage.Transaction) storage.Transaction
		want   storage.UpsertResult
	}{
		{"first write inserts", func(r storage.Transaction) storage.Transaction { return r }, storage.Inserted},
		{"same row is unchanged", func(r storage.Transaction) storage.Transaction { return r }, storage.Unchanged},
		{"a booked row updates", func(r storage.Transaction) storage.Transaction { r.Status = "booked"; return r }, storage.Updated},
		{"the booked row again is unchanged", func(r storage.Transaction) storage.Transaction { r.Status = "booked"; return r }, storage.Unchanged},
	}

	var current storage.Transaction

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			current = tt.change(current)
			if current.ExternalID == "" {
				current = row
			}

			var got storage.UpsertResult

			err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
				var err error

				got, err = e.store.Transactions().UpsertProvider(ctx, current)

				return err
			})
			if err != nil {
				t.Fatalf("UpsertProvider: %v", err)
			}

			if got != tt.want {
				t.Errorf("result = %v, want %v", got, tt.want)
			}
		})
	}

	var rows []storage.Transaction

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		var err error

		rows, err = e.store.Transactions().List(ctx, storage.TransactionFilter{Limit: 10})

		return err
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(rows) != 1 || rows[0].Status != "booked" {
		t.Fatalf("rows = %+v, want one booked row", rows)
	}
}

func TestTransactions_listPagesByKeyset(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()
	tenant, _ := e.seedTenant(t)
	_, acc := e.ledgerFixture(t, tenant.ID)

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		for i, d := range []string{"2026-12-03", "2026-12-03", "2026-12-02", "2026-12-01", ""} {
			row := storage.Transaction{
				AccountID: acc.ID, ExternalID: "tx-" + string(rune('a'+i)), Status: "booked",
				Amount: money.FromInt(int64(i + 1)), Currency: "EUR",
			}
			if d != "" {
				row.BookingDate = day(d)
			}

			if _, err := e.store.Transactions().UpsertProvider(ctx, row); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	seen := map[uuid.UUID]bool{}

	var after *storage.TransactionCursor

	for page := 0; page < 5; page++ {
		var rows []storage.Transaction

		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			var err error

			rows, err = e.store.Transactions().List(ctx, storage.TransactionFilter{Limit: 2, After: after})

			return err
		})
		if err != nil {
			t.Fatalf("List page %d: %v", page, err)
		}

		if len(rows) == 0 {
			break
		}

		for _, r := range rows {
			if seen[r.ID] {
				t.Fatalf("row %s returned twice", r.ID)
			}

			seen[r.ID] = true
		}

		last := rows[len(rows)-1]
		after = &storage.TransactionCursor{Date: last.BookingDate, ID: last.ID}
	}

	if len(seen) != 5 {
		t.Errorf("paged %d rows, want 5", len(seen))
	}
}

func TestTransactions_manualRowsOnly(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()
	tenant, _ := e.seedTenant(t)
	_, acc := e.ledgerFixture(t, tenant.ID)

	var provided, manual storage.Transaction

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		if _, err := e.store.Transactions().UpsertProvider(ctx, storage.Transaction{
			AccountID: acc.ID, ExternalID: "tx-1", Status: "booked", Amount: money.FromInt(5), Currency: "EUR",
			BookingDate: day("2026-12-01"),
		}); err != nil {
			return err
		}

		rows, err := e.store.Transactions().List(ctx, storage.TransactionFilter{Limit: 5})
		if err != nil {
			return err
		}

		provided = rows[0]

		manual, err = e.store.Transactions().CreateManual(ctx, storage.Transaction{
			AccountID: acc.ID, Status: "booked", Amount: money.MustParse("-3.20"), Currency: "EUR",
			BookingDate: day("2026-12-02"),
		})

		return err
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	creditor := "Bakery"

	err = e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		got, err := e.store.Transactions().UpdateManual(ctx, manual.ID, storage.TransactionPatch{Creditor: &creditor})
		if err != nil {
			return err
		}

		if got.Creditor != creditor || got.Source != storage.SourceManual {
			t.Errorf("patched row = %+v", got)
		}

		if _, err := e.store.Transactions().UpdateManual(ctx, provided.ID, storage.TransactionPatch{Creditor: &creditor}); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("patch of a provider row: %v, want ErrNotFound", err)
		}

		if err := e.store.Transactions().DeleteManual(ctx, provided.ID); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("delete of a provider row: %v, want ErrNotFound", err)
		}

		return e.store.Transactions().DeleteManual(ctx, manual.ID)
	})
	if err != nil {
		t.Fatalf("manual row: %v", err)
	}
}

func TestBalances_manualConflictAndProviderUpsert(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()
	tenant, _ := e.seedTenant(t)
	_, acc := e.ledgerFixture(t, tenant.ID)

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		b := storage.Balance{AccountID: acc.ID, Amount: money.MustParse("100.10"), Currency: "EUR", AsOf: day("2026-12-01")}

		if _, err := e.store.Balances().UpsertProvider(ctx, b); err != nil {
			return err
		}

		b.Amount = money.MustParse("200.20")

		got, err := e.store.Balances().UpsertProvider(ctx, b)
		if err != nil {
			return err
		}

		if !got.Amount.Equal(b.Amount) {
			t.Errorf("amount = %s, want %s", got.Amount, b.Amount)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}

	b := storage.Balance{AccountID: acc.ID, Amount: money.FromInt(1), Currency: "EUR", AsOf: day("2026-12-01")}

	err = e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		if _, err := e.store.Balances().Create(ctx, b); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		t.Fatalf("manual balance on a day with a provider balance: %v", err)
	}

	err = e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		_, err := e.store.Balances().Create(ctx, b)

		return err
	})
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("second manual balance: %v, want ErrConflict", err)
	}
}

func TestConnections_retryNotBefore(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()
	tenant, _ := e.seedTenant(t)

	until := time.Now().Add(90 * time.Second).UTC().Truncate(time.Microsecond)

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		repo := e.store.Connections()

		conn, err := repo.Create(ctx, storage.Connection{Kind: storage.KindMock, Name: "Mock"})
		if err != nil {
			return err
		}

		if !conn.RetryNotBefore.IsZero() {
			t.Errorf("new connection RetryNotBefore = %v, want zero", conn.RetryNotBefore)
		}

		set, err := repo.SetRetryNotBefore(ctx, conn.ID, until)
		if err != nil {
			return err
		}

		got, err := repo.Get(ctx, conn.ID)
		if err != nil {
			return err
		}

		if !set.RetryNotBefore.Equal(until) || !got.RetryNotBefore.Equal(until) {
			t.Errorf("RetryNotBefore = %v and %v, want %v", set.RetryNotBefore, got.RetryNotBefore, until)
		}

		cleared, err := repo.SetRetryNotBefore(ctx, conn.ID, time.Time{})
		if err != nil {
			return err
		}

		if !cleared.RetryNotBefore.IsZero() {
			t.Errorf("cleared RetryNotBefore = %v, want zero", cleared.RetryNotBefore)
		}

		if _, err := repo.SetRetryNotBefore(ctx, uuid.New(), until); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("unknown connection: %v, want ErrNotFound", err)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("retry not before: %v", err)
	}
}

func TestConnections_authorisation(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()
	tenant, _ := e.seedTenant(t)

	expires := time.Now().Add(15 * time.Minute).UTC().Truncate(time.Microsecond)
	consent := time.Now().Add(90 * 24 * time.Hour).UTC().Truncate(time.Microsecond)

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		repo := e.store.Connections()

		conn, err := repo.Create(ctx, storage.Connection{Kind: storage.KindEnableBanking, Name: "Bank"})
		if err != nil {
			return err
		}

		if conn.Status != storage.StatusPending || conn.Auth.Started() {
			t.Errorf("new connection = status %q, auth %+v, want pending without authorisation", conn.Status, conn.Auth)
		}

		mock, err := repo.Create(ctx, storage.Connection{Kind: storage.KindMock, Name: "Mock"})
		if err != nil {
			return err
		}

		if mock.Status != storage.StatusActive {
			t.Errorf("mock status = %q, want active", mock.Status)
		}

		got, err := repo.SetAuthorisation(ctx, conn.ID, storage.ConnectionAuth{
			StateHash: []byte{1, 2, 3}, ExpiresAt: expires, BankName: "Test Bank", BankCountry: "DE",
		})
		if err != nil {
			return err
		}

		if !got.Auth.Started() || got.Auth.BankName != "Test Bank" || got.Auth.BankCountry != "DE" || !got.Auth.ExpiresAt.Equal(expires) {
			t.Errorf("stored authorisation = %+v", got.Auth)
		}

		cleared, err := repo.ClearAuthorisation(ctx, conn.ID)
		if err != nil {
			return err
		}

		if cleared.Auth.Started() {
			t.Errorf("cleared authorisation = %+v", cleared.Auth)
		}

		if _, err := repo.SetAuthorisation(ctx, conn.ID, storage.ConnectionAuth{
			StateHash: []byte{4}, ExpiresAt: expires, BankName: "Test Bank", BankCountry: "DE",
		}); err != nil {
			return err
		}

		done, err := repo.CompleteAuthorisation(ctx, conn.ID, []byte("sealed"), consent)
		if err != nil {
			return err
		}

		if done.Status != storage.StatusActive || !done.ConsentExpiresAt.Equal(consent) ||
			string(done.ProviderSession) != "sealed" || done.Auth.Started() {
			t.Errorf("completed connection = %+v", done)
		}

		if _, err := repo.SetAuthorisation(ctx, uuid.New(), storage.ConnectionAuth{
			StateHash: []byte{5}, ExpiresAt: expires, BankName: "Test Bank", BankCountry: "DE",
		}); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("unknown connection: %v, want ErrNotFound", err)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("authorisation: %v", err)
	}
}

func TestConnections_deleteRemovesItsLedger(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()
	tenant, _ := e.seedTenant(t)
	conn, acc := e.ledgerFixture(t, tenant.ID)

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		if _, err := e.store.Transactions().UpsertProvider(ctx, storage.Transaction{
			AccountID: acc.ID, ExternalID: "tx-1", Status: "booked", Amount: money.FromInt(1), Currency: "EUR",
		}); err != nil {
			return err
		}

		if _, err := e.store.Balances().UpsertProvider(ctx, storage.Balance{
			AccountID: acc.ID, Amount: money.FromInt(1), Currency: "EUR", AsOf: day("2026-12-01"),
		}); err != nil {
			return err
		}

		if _, err := e.store.SyncRuns().Start(ctx, conn.ID, time.Now()); err != nil {
			return err
		}

		return e.store.Connections().Delete(ctx, conn.ID)
	})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}

	for _, table := range []string{"provider_connections", "accounts", "transactions", "balances", "sync_runs"} {
		if n := e.countAs(t, table, "app.tenant_id", tenant.ID.String()); n != 0 {
			t.Errorf("%s keeps %d rows", table, n)
		}
	}
}

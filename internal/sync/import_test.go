// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package sync_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/sync"
)

func statement(withAccount bool) provider.Statement {
	st := provider.Statement{
		Balances: []provider.Balance{{Amount: money.MustParse("250.00"), Currency: "EUR", AsOf: start}},
		Transactions: []provider.Transaction{
			{ExternalID: "r-1", Status: provider.Booked, Amount: money.MustParse("-9.99"), Creditor: "Shop", BookingDate: start},
			{ExternalID: "r-2", Status: provider.Booked, Amount: money.MustParse("1200.00"), Debtor: "Employer", BookingDate: start},
		},
	}

	if withAccount {
		st.Account = &provider.Account{ExternalID: "acct-file", Name: "Giro file", Currency: "EUR", Kind: provider.Checking}
	}

	return st
}

func TestService_Import(t *testing.T) {
	t.Parallel()

	t.Run("a file with an account creates it and imports once", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindFileImport)

		got, err := e.svc.Import(context.Background(), e.tenant, c.ID, nil, statement(true))
		if err != nil {
			t.Fatalf("Import: %v", err)
		}

		if want := (sync.ImportResult{Imported: 2}); got != want {
			t.Errorf("first result = %+v, want %+v", got, want)
		}

		got, err = e.svc.Import(context.Background(), e.tenant, c.ID, nil, statement(true))
		if err != nil {
			t.Fatalf("second Import: %v", err)
		}

		if want := (sync.ImportResult{Skipped: 2}); got != want {
			t.Errorf("second result = %+v, want %+v", got, want)
		}

		if n := len(e.transactions(t)); n != 2 {
			t.Errorf("rows = %d, want 2", n)
		}
	})

	t.Run("a changed row counts as updated", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindFileImport)

		if _, err := e.svc.Import(context.Background(), e.tenant, c.ID, nil, statement(true)); err != nil {
			t.Fatalf("Import: %v", err)
		}

		changed := statement(true)
		changed.Transactions[0].Creditor = "Other Shop"

		got, err := e.svc.Import(context.Background(), e.tenant, c.ID, nil, changed)
		if err != nil {
			t.Fatalf("second Import: %v", err)
		}

		if want := (sync.ImportResult{Updated: 1, Skipped: 1}); got != want {
			t.Errorf("result = %+v, want %+v", got, want)
		}
	})

	t.Run("a file without an account needs one", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindFileImport)

		if _, err := e.svc.Import(context.Background(), e.tenant, c.ID, nil, statement(false)); !errors.Is(err, sync.ErrAccountRequired) {
			t.Fatalf("error = %v, want ErrAccountRequired", err)
		}
	})

	t.Run("a named account takes the rows", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindFileImport)

		var accID uuid.UUID

		err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
			a, err := e.store.Accounts().Create(ctx, storage.Account{ConnectionID: c.ID, Name: "Cash", Currency: "EUR", Kind: "cash"})
			accID = a.ID

			return err
		})
		if err != nil {
			t.Fatalf("create account: %v", err)
		}

		if _, err := e.svc.Import(context.Background(), e.tenant, c.ID, &accID, statement(false)); err != nil {
			t.Fatalf("Import: %v", err)
		}

		for _, r := range e.transactions(t) {
			if r.AccountID != accID {
				t.Errorf("row %s sits on another account", r.ExternalID)
			}
		}
	})

	t.Run("an account of another connection is not found", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindFileImport)
		other := e.connection(t, storage.KindFileImport)

		var accID uuid.UUID

		err := e.store.WithTenant(context.Background(), e.tenant, func(ctx context.Context) error {
			a, err := e.store.Accounts().Create(ctx, storage.Account{ConnectionID: other.ID, Name: "Cash", Currency: "EUR", Kind: "cash"})
			accID = a.ID

			return err
		})
		if err != nil {
			t.Fatalf("create account: %v", err)
		}

		if _, err := e.svc.Import(context.Background(), e.tenant, c.ID, &accID, statement(false)); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("error = %v, want ErrNotFound", err)
		}
	})

	t.Run("another kind takes no file", func(t *testing.T) {
		t.Parallel()

		e := newEnv(t)
		c := e.connection(t, storage.KindMock)

		if _, err := e.svc.Import(context.Background(), e.tenant, c.ID, nil, statement(true)); !errors.Is(err, sync.ErrNotFileImport) {
			t.Fatalf("error = %v, want ErrNotFileImport", err)
		}
	})
}

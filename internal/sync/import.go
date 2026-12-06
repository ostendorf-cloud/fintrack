// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package sync

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// ImportResult counts the rows of one import. Imported rows are new. Updated
// rows were in the ledger and changed. Skipped rows were in the ledger and are
// the same.
type ImportResult struct {
	Imported int
	Updated  int
	Skipped  int
}

// Import writes a parsed file into the ledger. The connection must be of kind
// file_import. A file that names an account (CAMT.053) finds or creates it by
// that id. A file without one (CSV) needs accountID. Importing the same file
// twice stores nothing the second time.
func (s *Service) Import(ctx context.Context, tenantID, connectionID uuid.UUID, accountID *uuid.UUID, st provider.Statement) (ImportResult, error) {
	var res ImportResult

	err := s.store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		conn, err := s.store.Connections().Lock(ctx, connectionID)
		if err != nil {
			return err
		}

		if conn.Kind != storage.KindFileImport {
			return ErrNotFileImport
		}

		acc, err := s.importAccount(ctx, conn, accountID, st.Account)
		if err != nil {
			return err
		}

		for _, t := range st.Transactions {
			r, err := s.store.Transactions().UpsertProvider(ctx, toStorage(acc, t))
			if err != nil {
				return fmt.Errorf("store transaction: %w", err)
			}

			switch r {
			case storage.Inserted:
				res.Imported++
			case storage.Updated:
				res.Updated++
			default:
				res.Skipped++
			}
		}

		for _, b := range st.Balances {
			if _, err := s.store.Balances().UpsertProvider(ctx, storage.Balance{
				AccountID: acc.ID, Amount: b.Amount, Currency: b.Currency, AsOf: b.AsOf,
			}); err != nil {
				return fmt.Errorf("store balance: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}

	return res, nil
}

func (s *Service) importAccount(ctx context.Context, conn storage.Connection, accountID *uuid.UUID, file *provider.Account) (storage.Account, error) {
	if accountID != nil {
		acc, err := s.store.Accounts().Get(ctx, *accountID)
		if err != nil {
			return storage.Account{}, err
		}

		// An account of another connection is none of this import's business.
		if acc.ConnectionID != conn.ID {
			return storage.Account{}, storage.ErrNotFound
		}

		return acc, nil
	}

	if file == nil {
		return storage.Account{}, ErrAccountRequired
	}

	acc, err := s.store.Accounts().FindByExternalID(ctx, conn.ID, file.ExternalID)

	switch {
	case err == nil:
		return acc, nil
	case !errors.Is(err, storage.ErrNotFound):
		return storage.Account{}, err
	}

	return s.store.Accounts().Create(ctx, storage.Account{
		ConnectionID: conn.ID, ExternalID: file.ExternalID, Name: file.Name, Currency: file.Currency, Kind: string(file.Kind),
	})
}

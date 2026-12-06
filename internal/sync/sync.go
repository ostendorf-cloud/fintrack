// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package sync runs provider syncs and file imports and writes the ledger.
//
// A sync stores each transaction once by account and external id, keeps the
// raw payload, resumes from the cursor of each account and tracks the consent
// expiry of the connection. A provider may repeat rows around its cursor, so
// a second run over the same rows changes nothing.
package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	stdsync "sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/provider/mock"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

const (
	// MaxRuns is the number of sync calls per connection in one window.
	MaxRuns = 4

	// Window is the span the limit counts over.
	Window = 24 * time.Hour

	// staleRun is how long a run may stay in the running state before a new
	// call ignores it. A crash leaves such a run behind.
	staleRun = 15 * time.Minute

	// runTimeout bounds one background run.
	runTimeout = 10 * time.Minute

	// ExpiringWithin is the span before the consent end that marks a
	// connection as expiring.
	ExpiringWithin = 14 * 24 * time.Hour

	// maxPages stops a provider that never ends a transaction list.
	maxPages = 1000
)

// Error codes recorded on a failed run. They never carry provider text.
const (
	CodeConsentExpired = "consent_expired"
	CodeProvider       = "provider_error"
	CodeRateLimited    = "rate_limited"
	CodeStalledCursor  = "stalled_cursor"
	CodeStorage        = "storage_error"
)

var (
	// ErrNotSyncable means the connection kind has no provider to call.
	ErrNotSyncable = errors.New("connection kind cannot be synced")

	// ErrBusy means a run of the connection is still going.
	ErrBusy = errors.New("a sync of this connection is running")

	// ErrNotFileImport means the connection takes no import file.
	ErrNotFileImport = errors.New("connection is not of kind file_import")

	// ErrAccountRequired means a file names no account and the caller gave none.
	ErrAccountRequired = errors.New("the file names no account")

	// ErrStalledCursor means a provider said more rows follow but gave no new cursor.
	ErrStalledCursor = errors.New("provider cursor did not advance")
)

// RateLimitError means the connection used all its calls of the window.
type RateLimitError struct {
	RetryAfter time.Duration
}

// Error implements error.
func (e *RateLimitError) Error() string {
	return fmt.Sprintf("sync limit reached, retry in %s", e.RetryAfter.Round(time.Second))
}

// Factory builds the provider of a connection. It answers ErrNotSyncable for
// a kind that has none.
type Factory func(storage.Connection) (provider.Provider, error)

// MockFactory serves the mock provider for connections of kind mock. Every
// other kind answers ErrNotSyncable, which is the state of the providers
// that are built later.
func MockFactory(now func() time.Time) Factory {
	return func(c storage.Connection) (provider.Provider, error) {
		if c.Kind != storage.KindMock {
			return nil, ErrNotSyncable
		}

		return mock.New(mock.Options{Now: now}), nil
	}
}

// Service runs syncs and imports. It is safe for concurrent use.
type Service struct {
	store   storage.Store
	factory Factory
	logger  *slog.Logger
	now     func() time.Time
	wg      stdsync.WaitGroup
}

// New builds a service. A nil now is time.Now.
func New(store storage.Store, factory Factory, logger *slog.Logger, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}

	return &Service{store: store, factory: factory, logger: logger, now: now}
}

// Start reserves a run and executes it in the background. It returns the
// connection as it is when the run starts. Wait ends when the run is done.
func (s *Service) Start(ctx context.Context, tenantID, connectionID uuid.UUID) (storage.Connection, error) {
	conn, run, err := s.Reserve(ctx, tenantID, connectionID)
	if err != nil {
		return storage.Connection{}, err
	}

	// The run outlives the request that started it.
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), runTimeout)

	s.wg.Add(1)

	go func() {
		defer s.wg.Done()
		defer cancel()

		if err := s.Run(bg, tenantID, conn, run); err != nil {
			s.logger.WarnContext(bg, "sync failed", "connection_id", conn.ID, "run_id", run.ID, "err", err)
		}
	}()

	return conn, nil
}

// Wait blocks until every background run ended or ctx is done.
func (s *Service) Wait(ctx context.Context) error {
	done := make(chan struct{})

	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Reserve checks the limits and records a running run. It answers
// storage.ErrNotFound for an unknown connection, ErrNotSyncable, ErrBusy or
// a *RateLimitError.
func (s *Service) Reserve(ctx context.Context, tenantID, connectionID uuid.UUID) (storage.Connection, storage.SyncRun, error) {
	var (
		conn storage.Connection
		run  storage.SyncRun
	)

	err := s.store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		c, err := s.store.Connections().Lock(ctx, connectionID)
		if err != nil {
			return err
		}

		// A kind without a provider burns no call of the window.
		if _, err := s.factory(c); err != nil {
			return err
		}

		now := s.now()

		runs, err := s.store.SyncRuns().Since(ctx, c.ID, now.Add(-Window))
		if err != nil {
			return err
		}

		for _, r := range runs {
			if r.Status == storage.RunRunning && now.Sub(r.StartedAt) < staleRun {
				return ErrBusy
			}
		}

		// The provider's own hint counts while it lies in the future.
		var wait time.Duration
		if c.RetryNotBefore.After(now) {
			wait = c.RetryNotBefore.Sub(now)
		}

		if len(runs) >= MaxRuns {
			// The call that frees a slot is the one MaxRuns back from the newest.
			oldest := runs[len(runs)-MaxRuns]

			wait = max(wait, oldest.StartedAt.Add(Window).Sub(now))
		}

		if wait > 0 {
			return &RateLimitError{RetryAfter: max(wait, time.Second)}
		}

		r, err := s.store.SyncRuns().Start(ctx, c.ID, now)
		if err != nil {
			return err
		}

		conn, run = c, r

		return nil
	})
	if err != nil {
		return storage.Connection{}, storage.SyncRun{}, err
	}

	return conn, run, nil
}

// Run executes a reserved run and closes it. A provider failure is recorded
// on the run and the connection and returned.
func (s *Service) Run(ctx context.Context, tenantID uuid.UUID, conn storage.Connection, run storage.SyncRun) error {
	counts, code, runErr := s.sync(ctx, tenantID, conn)

	status := storage.RunSucceeded
	if runErr != nil {
		status = storage.RunFailed
	}

	// The run must close even when the sync context ended.
	closeCtx := context.WithoutCancel(ctx)

	err := s.store.WithTenant(closeCtx, tenantID, func(ctx context.Context) error {
		return s.store.SyncRuns().Finish(ctx, run.ID, storage.SyncRunResult{
			Status: status, ErrorCode: code, FinishedAt: s.now(), Inserted: counts.inserted, Updated: counts.updated,
		})
	})
	if err != nil {
		return errors.Join(runErr, fmt.Errorf("close run: %w", err))
	}

	return runErr
}

type counts struct{ inserted, updated int }

// sync does the work of one run and returns the error code to record.
func (s *Service) sync(ctx context.Context, tenantID uuid.UUID, conn storage.Connection) (counts, string, error) {
	var n counts

	p, err := s.factory(conn)
	if err != nil {
		return n, CodeProvider, err
	}

	status, expires, err := s.consent(ctx, p)
	if err != nil {
		st, code := outcome(err, CodeProvider)

		return n, code, s.fail(ctx, tenantID, conn, st, expires, fmt.Errorf("consent expiry: %w", err))
	}

	if status == storage.StatusExpired {
		err := s.fail(ctx, tenantID, conn, storage.StatusExpired, expires, provider.ErrConsentExpired)

		return n, CodeConsentExpired, err
	}

	code, err := s.pull(ctx, tenantID, conn, p, &n)
	if err != nil {
		st, code := outcome(err, code)

		return n, code, s.fail(ctx, tenantID, conn, st, expires, err)
	}

	err = s.store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		_, err := s.store.Connections().SetSync(ctx, conn.ID, storage.ConnectionSync{
			Status: status, ConsentExpiresAt: expires, LastSyncedAt: s.now(),
		})

		return err
	})
	if err != nil {
		return n, CodeStorage, fmt.Errorf("record sync: %w", err)
	}

	return n, "", nil
}

// consent reads the consent end and maps it to a connection status.
func (s *Service) consent(ctx context.Context, p provider.Provider) (string, time.Time, error) {
	expires, ok, err := p.ConsentExpiry(ctx)
	if err != nil {
		return "", time.Time{}, err
	}

	if !ok {
		return storage.StatusActive, time.Time{}, nil
	}

	now := s.now()

	switch {
	case !expires.After(now):
		return storage.StatusExpired, expires, nil
	case expires.Sub(now) <= ExpiringWithin:
		return storage.StatusExpiring, expires, nil
	default:
		return storage.StatusActive, expires, nil
	}
}

// outcome maps a provider failure to the connection status and the run code.
// A rate limit leaves the connection as it is: the pages stored so far stay,
// and the error text carries the provider's retry hint. A consent that ended
// needs a new grant from the user, so the connection is expired. A provider
// reports a session it cannot use the same way. Anything else is an error. fallback is the code
// for the last case.
func outcome(err error, fallback string) (status, code string) {
	var limited *provider.RateLimitedError

	switch {
	case errors.As(err, &limited):
		return "", CodeRateLimited
	case errors.Is(err, provider.ErrConsentExpired):
		return storage.StatusExpired, CodeConsentExpired
	default:
		return storage.StatusError, fallback
	}
}

// fail records the status on the connection and returns cause. An empty status
// records nothing. A failure to record is joined to it.
func (s *Service) fail(ctx context.Context, tenantID uuid.UUID, conn storage.Connection, status string, expires time.Time, cause error) error {
	var limited *provider.RateLimitedError

	if errors.As(cause, &limited) {
		// Keep the hint, so the next call answers with it.
		until := s.now().Add(limited.RetryAfter)

		err := s.store.WithTenant(context.WithoutCancel(ctx), tenantID, func(ctx context.Context) error {
			_, err := s.store.Connections().SetRetryNotBefore(ctx, conn.ID, until)

			return err
		})
		if err != nil {
			return errors.Join(cause, fmt.Errorf("record retry time: %w", err))
		}
	}

	if status == "" {
		return cause
	}

	err := s.store.WithTenant(context.WithoutCancel(ctx), tenantID, func(ctx context.Context) error {
		_, err := s.store.Connections().SetSync(ctx, conn.ID, storage.ConnectionSync{Status: status, ConsentExpiresAt: expires})

		return err
	})
	if err != nil {
		return errors.Join(cause, fmt.Errorf("record status: %w", err))
	}

	return cause
}

// pull copies accounts, balances and transactions into the ledger.
func (s *Service) pull(ctx context.Context, tenantID uuid.UUID, conn storage.Connection, p provider.Provider, n *counts) (string, error) {
	remote, err := p.Accounts(ctx)
	if err != nil {
		return codeFor(err), fmt.Errorf("list accounts: %w", err)
	}

	for _, ra := range remote {
		acc, err := s.ensureAccount(ctx, tenantID, conn.ID, ra)
		if err != nil {
			return CodeStorage, err
		}

		if err := s.pullBalances(ctx, tenantID, p, acc, ra); err != nil {
			return codeFor(err), err
		}

		if code, err := s.pullTransactions(ctx, tenantID, p, acc, n); err != nil {
			return code, err
		}
	}

	return "", nil
}

func codeFor(err error) string {
	switch {
	case errors.Is(err, provider.ErrConsentExpired):
		return CodeConsentExpired
	case errors.Is(err, ErrStalledCursor):
		return CodeStalledCursor
	default:
		return CodeProvider
	}
}

func (s *Service) ensureAccount(ctx context.Context, tenantID, connectionID uuid.UUID, ra provider.Account) (storage.Account, error) {
	var acc storage.Account

	err := s.store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		found, err := s.store.Accounts().FindByExternalID(ctx, connectionID, ra.ExternalID)

		switch {
		case err == nil:
			acc = found

			return nil
		case !errors.Is(err, storage.ErrNotFound):
			return err
		}

		acc, err = s.store.Accounts().Create(ctx, storage.Account{
			ConnectionID: connectionID, ExternalID: ra.ExternalID, Name: ra.Name, Currency: ra.Currency, Kind: string(ra.Kind),
		})

		return err
	})
	if err != nil {
		return storage.Account{}, fmt.Errorf("store account: %w", err)
	}

	return acc, nil
}

func (s *Service) pullBalances(ctx context.Context, tenantID uuid.UUID, p provider.Provider, acc storage.Account, ra provider.Account) error {
	bals, err := p.Balances(ctx, ra.ExternalID)
	if err != nil {
		return fmt.Errorf("list balances: %w", err)
	}

	return s.store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		for _, b := range bals {
			// A provider that dates no balance gets the day of this sync.
			asOf := b.AsOf
			if asOf.IsZero() {
				asOf = s.now().UTC().Truncate(24 * time.Hour)
			}

			if _, err := s.store.Balances().UpsertProvider(ctx, storage.Balance{
				AccountID: acc.ID, Amount: b.Amount, Currency: b.Currency, AsOf: asOf,
			}); err != nil {
				return fmt.Errorf("store balance: %w", err)
			}
		}

		return nil
	})
}

// pullTransactions pages through the rows since the stored cursor. Each page
// and its cursor commit together, so an interrupted run resumes at the last
// stored page.
func (s *Service) pullTransactions(ctx context.Context, tenantID uuid.UUID, p provider.Provider, acc storage.Account, n *counts) (string, error) {
	cursor := acc.SyncCursor

	for range maxPages {
		page, err := p.Transactions(ctx, acc.ExternalID, cursor)
		if err != nil {
			return codeFor(err), fmt.Errorf("list transactions: %w", err)
		}

		next := page.NextCursor
		if next == "" {
			next = cursor
		}

		err = s.store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
			for _, t := range page.Transactions {
				res, err := s.store.Transactions().UpsertProvider(ctx, toStorage(acc, t))
				if err != nil {
					return fmt.Errorf("store transaction: %w", err)
				}

				switch res {
				case storage.Inserted:
					n.inserted++
				case storage.Updated:
					n.updated++
				case storage.Unchanged:
				}
			}

			if next == cursor {
				return nil
			}

			return s.store.Accounts().SetCursor(ctx, acc.ID, next)
		})
		if err != nil {
			return CodeStorage, err
		}

		if !page.More {
			return "", nil
		}

		if next == cursor {
			return CodeStalledCursor, fmt.Errorf("account %s: %w", acc.ExternalID, ErrStalledCursor)
		}

		cursor = next
	}

	return CodeStalledCursor, fmt.Errorf("account %s: %w", acc.ExternalID, ErrStalledCursor)
}

func toStorage(acc storage.Account, t provider.Transaction) storage.Transaction {
	currency := t.Currency
	if currency == "" {
		currency = acc.Currency
	}

	return storage.Transaction{
		AccountID: acc.ID, ExternalID: t.ExternalID, Status: string(t.Status), Amount: t.Amount, Currency: currency,
		Creditor: t.Creditor, Debtor: t.Debtor, Remittance: t.Remittance, BankCode: t.BankCode,
		BookingDate: t.BookingDate, ValueDate: t.ValueDate, Raw: t.Raw,
	}
}

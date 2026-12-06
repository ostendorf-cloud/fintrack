// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package postgres is the only implementation of the internal/storage
// interfaces. Nothing outside it imports pgx or the generated sqlc code.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/postgres/sqlcgen"
)

// pgUniqueViolation is the SQLSTATE of a unique constraint violation.
const pgUniqueViolation = "23505"

// Store implements storage.Store on a connection pool.
type Store struct {
	pool *pgxpool.Pool
}

var _ storage.Store = (*Store)(nil)

// NewPool opens a pool and checks it can reach the database. User and
// password are set on the parsed config, never spliced into one string, so
// no error path can echo the password.
func NewPool(ctx context.Context, databaseURL, user, password string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("parse database url: the value is not shown")
	}

	cfg.ConnConfig.User = user
	cfg.ConnConfig.Password = password

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("ping: %w", err)
	}

	return pool, nil
}

// NewStore wraps an open pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping reports whether the database answers. It backs the readiness probe.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// Tenants returns the tenant repository.
func (s *Store) Tenants() storage.TenantRepository { return tenants{} }

// Users returns the user repository.
func (s *Store) Users() storage.UserRepository { return users{} }

// Connections returns the connection repository.
func (s *Store) Connections() storage.ConnectionRepository { return connections{} }

// Accounts returns the account repository.
func (s *Store) Accounts() storage.AccountRepository { return accounts{} }

// Balances returns the balance repository.
func (s *Store) Balances() storage.BalanceRepository { return balances{} }

// Transactions returns the transaction repository.
func (s *Store) Transactions() storage.TransactionRepository { return transactions{} }

// SyncRuns returns the sync run repository.
func (s *Store) SyncRuns() storage.SyncRunRepository { return syncRuns{} }

// txContextKey keys the scoped transaction on a context. Nothing outside
// this package can build it.
type txContextKey struct{}

// WithTenant implements storage.Scope. set_config with is_local true is
// the bind parameter form of SET LOCAL. It ties the setting to this
// transaction, so a pooled connection carries nothing over from the last
// tenant.
func (s *Store) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(ctx context.Context) error) error {
	return s.scoped(ctx, "app.tenant_id", tenantID.String(), fn)
}

// WithLogin implements storage.Scope.
func (s *Store) WithLogin(ctx context.Context, email string, fn func(ctx context.Context) error) error {
	return s.scoped(ctx, "app.login_email", email, fn)
}

func (s *Store) scoped(ctx context.Context, setting, value string, fn func(ctx context.Context) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin scoped transaction: %w", err)
	}

	defer func() {
		// A rollback after a commit returns ErrTxClosed, which is expected.
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `SELECT set_config($1, $2, true)`, setting, value); err != nil {
		return fmt.Errorf("set scope: %w", err)
	}

	if err := fn(context.WithValue(ctx, txContextKey{}, tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit scoped transaction: %w", err)
	}

	return nil
}

// queries returns the sqlc queries bound to the scoped transaction, or
// storage.ErrNoScope. It never falls back to the pool.
func queries(ctx context.Context) (*sqlcgen.Queries, error) {
	tx, ok := ctx.Value(txContextKey{}).(pgx.Tx)
	if !ok {
		return nil, storage.ErrNoScope
	}

	return sqlcgen.New(tx), nil
}

// mapError turns a pgx error into a storage sentinel, so a caller never
// imports pgx to recognize one.
func mapError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return storage.ErrNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return storage.ErrConflict
	}

	return fmt.Errorf("postgres: %w", err)
}

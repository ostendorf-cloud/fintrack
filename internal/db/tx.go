// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/fintrack/internal/db/sqlcgen"
)

// InTx runs fn in one transaction without a person: for the global tables only. A query on a table
// with row-level security finds no row in it.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *sqlcgen.Queries) error) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error { return fn(sqlcgen.New(tx)) })
}

// InUserTx runs fn in one transaction that sees and writes only what the person may. This is the
// only place that sets the person. The setting is local to the transaction, so a pooled connection
// does not keep it.
func InUserTx(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return inTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", userID.String()); err != nil {
			return fmt.Errorf("set the person of the transaction: %w", err)
		}
		return fn(sqlcgen.New(tx))
	})
}

func inTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// IsNoRows reports whether a query found no row.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// IsUniqueViolation reports whether err breaks a unique constraint.
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// CheckRole refuses a database role that row-level security does not bind.
func CheckRole(ctx context.Context, pool *pgxpool.Pool) error {
	var super, bypass, owns bool
	err := pool.QueryRow(ctx, `
SELECT r.rolsuper, r.rolbypassrls,
       EXISTS (SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
               WHERE n.nspname = 'public' AND c.relkind = 'r' AND pg_has_role(r.oid, c.relowner, 'USAGE'))
FROM pg_roles r
WHERE r.rolname = current_user`).Scan(&super, &bypass, &owns)
	if err != nil {
		return fmt.Errorf("read the database role: %w", err)
	}
	if super || bypass || owns {
		return errors.New("the database role of the server must not be a superuser, have BYPASSRLS or own tables: use the role fintrack_app")
	}
	return nil
}

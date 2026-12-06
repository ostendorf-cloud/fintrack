//go:build integration

// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// This file needs a reachable Postgres with the migrations applied.
// "task test:integration" is the only target that sets the build tag.
package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/postgres"
)

// The test role is NOSUPERUSER and NOBYPASSRLS. A superuser bypasses row
// level security even when it is forced, so the assertions below prove
// nothing through the admin connection. The password is a fixture for a
// disposable test database.
//
// fixtureDigest stands in for a stored password digest. Nothing verifies it.
const fixtureDigest = "$argon2id$fixture"

const (
	testRole     = "fintrack_test_app"
	testPassword = "fintrack-test-only-not-a-real-secret"

	createRole = `DO $$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '` + testRole + `') THEN
    CREATE ROLE ` + testRole + ` LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '` + testPassword + `';
  END IF;
END $$`

	grantSchema = `GRANT USAGE ON SCHEMA public TO ` + testRole

	// grantsDir holds the files the compose stack applies to the real role.
	grantsDir = "../../../docker/postgres/grants"

	// shippedRole is the role name those files grant to.
	shippedRole = "fintrack_app"
)

var ledgerTables = []string{"tenants", "users", "provider_connections", "accounts", "categories", "projects", "rules", "transactions", "tags", "transaction_tags", "balances", "sync_runs"}

// grantStatements reads the shipped grants files, so the test role holds
// exactly what the real role holds and nothing more.
func grantStatements(t *testing.T) []string {
	t.Helper()

	dir := os.DirFS(grantsDir)

	files, err := fs.Glob(dir, "*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no grants files under %s: %v", grantsDir, err)
	}

	sort.Strings(files)

	stmts := make([]string, 0, len(files))

	for _, f := range files {
		raw, err := fs.ReadFile(dir, f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}

		stmts = append(stmts, strings.ReplaceAll(string(raw), shippedRole, testRole))
	}

	return stmts
}

type env struct {
	admin      *pgxpool.Pool
	restricted *pgxpool.Pool
	store      *postgres.Store
}

func setUp(t *testing.T) env {
	t.Helper()

	adminURL := os.Getenv("DATABASE_URL")
	if adminURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	ctx := context.Background()

	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}

	t.Cleanup(admin.Close)

	for _, stmt := range append([]string{createRole, grantSchema}, grantStatements(t)...) {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatalf("prepare test role: %v", err)
		}
	}

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}

	u.User = nil

	restricted, err := postgres.NewPool(ctx, u.String(), testRole, testPassword)
	if err != nil {
		t.Fatalf("open restricted pool: %v", err)
	}

	t.Cleanup(restricted.Close)

	return env{admin: admin, restricted: restricted, store: postgres.NewStore(restricted)}
}

// seedTenant creates a tenant with one user through the store, the same
// path the operator command takes.
func (e env) seedTenant(t *testing.T) (storage.Tenant, storage.User) {
	t.Helper()

	ctx := context.Background()
	tenantID := uuid.New()

	var (
		tenant storage.Tenant
		user   storage.User
	)

	err := e.store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		var err error

		tenant, err = e.store.Tenants().Create(ctx, storage.Tenant{ID: tenantID, Name: "Household"})
		if err != nil {
			return err
		}

		user, err = e.store.Users().Create(ctx, storage.User{
			ID:           uuid.New(),
			TenantID:     tenantID,
			Email:        "op-" + uuid.NewString() + "@example.org",
			PasswordHash: fixtureDigest,
		})

		return err
	})
	if err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	return tenant, user
}

// seedLedger inserts one row into every ledger table through the admin
// connection, which bypasses row level security.
func (e env) seedLedger(t *testing.T, tenantID uuid.UUID) (accountID, connectionID uuid.UUID) {
	t.Helper()

	ctx := context.Background()
	accountID = uuid.New()
	connectionID = uuid.New()
	categoryID := uuid.New()
	projectID := uuid.New()
	tagID := uuid.New()

	stmts := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO provider_connections (id, tenant_id, kind, name) VALUES ($1, $2, 'mock', 'Demo bank')`, []any{connectionID, tenantID}},
		{`INSERT INTO accounts (id, tenant_id, connection_id, name, currency, kind) VALUES ($1, $2, $3, 'Giro', 'EUR', 'checking')`, []any{accountID, tenantID, connectionID}},
		{`INSERT INTO categories (id, tenant_id, name) VALUES ($1, $2, 'Food')`, []any{categoryID, tenantID}},
		{`INSERT INTO projects (id, tenant_id, name, currency) VALUES ($1, $2, 'Renovation', 'EUR')`, []any{projectID, tenantID}},
		{`INSERT INTO rules (tenant_id, category_id) VALUES ($1, $2)`, []any{tenantID, categoryID}},
		{`INSERT INTO transactions (tenant_id, account_id, source, external_id, status, amount, currency)
		  VALUES ($1, $2, 'provider', 'tx-1', 'booked', -12.50, 'EUR')`, []any{tenantID, accountID}},
		{`INSERT INTO tags (id, tenant_id, name) VALUES ($1, $2, 'Holiday')`, []any{tagID, tenantID}},
		{`INSERT INTO transaction_tags (tenant_id, transaction_id, tag_id)
		  SELECT tenant_id, id, $2 FROM transactions WHERE tenant_id = $1`, []any{tenantID, tagID}},
		{`INSERT INTO balances (tenant_id, account_id, amount, currency, as_of, source)
		  VALUES ($1, $2, 1500.25, 'EUR', DATE '2026-12-01', 'provider')`, []any{tenantID, accountID}},
		{`INSERT INTO sync_runs (tenant_id, connection_id, started_at) VALUES ($1, $2, now())`, []any{tenantID, connectionID}},
	}

	for _, s := range stmts {
		if _, err := e.admin.Exec(ctx, s.sql, s.args...); err != nil {
			t.Fatalf("seed ledger: %v", err)
		}
	}

	return accountID, connectionID
}

// countAs counts the rows of table that a scoped restricted transaction
// sees. The query carries no predicate of its own.
func (e env) countAs(t *testing.T, table, setting, value string) int {
	t.Helper()

	ctx := context.Background()

	tx, err := e.restricted.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if setting != "" {
		if _, err := tx.Exec(ctx, "SELECT set_config($1, $2, true)", setting, value); err != nil {
			t.Fatalf("set scope: %v", err)
		}
	}

	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}

	return n
}

func TestRowLevelSecurity_everyTableIsIsolated(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()

	tenantA, _ := e.seedTenant(t)
	tenantB, _ := e.seedTenant(t)
	e.seedLedger(t, tenantA.ID)

	// adminCount counts the rows of one tenant through the admin connection,
	// which proves the rows exist whatever a scoped role sees.
	adminCount := func(table string, tenantID uuid.UUID) int {
		column := "tenant_id"
		if table == "tenants" {
			column = "id"
		}

		var n int
		if err := e.admin.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE "+column+" = $1", tenantID).Scan(&n); err != nil {
			t.Fatalf("admin count %s: %v", table, err)
		}

		return n
	}

	for _, table := range ledgerTables {
		t.Run(table, func(t *testing.T) {
			wantA, wantB := adminCount(table, tenantA.ID), adminCount(table, tenantB.ID)
			if wantA == 0 {
				t.Fatalf("no %s row exists for tenant A", table)
			}

			if got := e.countAs(t, table, "", ""); got != 0 {
				t.Errorf("restricted role without scope sees %d rows", got)
			}

			if got := e.countAs(t, table, "app.tenant_id", tenantA.ID.String()); got != wantA {
				t.Errorf("tenant A scope sees %d rows, want %d", got, wantA)
			}

			if got := e.countAs(t, table, "app.tenant_id", tenantB.ID.String()); got != wantB {
				t.Errorf("tenant B scope sees %d rows, want %d", got, wantB)
			}
		})
	}
}

func TestStore_scopes(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()

	tenantA, userA := e.seedTenant(t)
	_, userB := e.seedTenant(t)

	t.Run("another tenant's user is not found", func(t *testing.T) {
		err := e.store.WithTenant(ctx, tenantA.ID, func(ctx context.Context) error {
			_, err := e.store.Users().Get(ctx, userB.ID)

			return err
		})
		if !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("error = %v, want ErrNotFound", err)
		}
	})

	t.Run("a login scope finds only its own email", func(t *testing.T) {
		var found, other error

		err := e.store.WithLogin(ctx, userA.Email, func(ctx context.Context) error {
			_, found = e.store.Users().FindByEmail(ctx, userA.Email)
			_, other = e.store.Users().FindByEmail(ctx, userB.Email)

			return nil
		})
		if err != nil {
			t.Fatalf("WithLogin: %v", err)
		}

		if found != nil {
			t.Errorf("own email: %v", found)
		}

		if !errors.Is(other, storage.ErrNotFound) {
			t.Errorf("other email: %v, want ErrNotFound", other)
		}
	})

	t.Run("a repository call without a scope is refused", func(t *testing.T) {
		if _, err := e.store.Users().FindByEmail(ctx, userA.Email); !errors.Is(err, storage.ErrNoScope) {
			t.Fatalf("error = %v, want ErrNoScope", err)
		}
	})

	t.Run("a duplicate email is a conflict", func(t *testing.T) {
		err := e.store.WithTenant(ctx, tenantA.ID, func(ctx context.Context) error {
			_, err := e.store.Users().Create(ctx, storage.User{
				ID: uuid.New(), TenantID: tenantA.ID, Email: userA.Email, PasswordHash: fixtureDigest,
			})

			return err
		})
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("error = %v, want ErrConflict", err)
		}
	})
}

func TestConstraints(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()

	tenantA, _ := e.seedTenant(t)
	tenantB, _ := e.seedTenant(t)
	accountA, connectionA := e.seedLedger(t, tenantA.ID)

	// asTenant runs one statement in a restricted transaction scoped to a tenant.
	asTenant := func(tenantID uuid.UUID, sql string, args ...any) error {
		tx, err := e.restricted.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}

		defer func() { _ = tx.Rollback(ctx) }()

		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
			t.Fatalf("set scope: %v", err)
		}

		_, err = tx.Exec(ctx, sql, args...)

		return err
	}

	tests := []struct {
		name           string
		tenant         uuid.UUID
		sql            string
		args           []any
		wantCode       string
		wantConstraint string
	}{
		{
			name:   "a row for another tenant fails the policy",
			tenant: tenantB.ID,
			sql:    `INSERT INTO accounts (tenant_id, connection_id, name, currency, kind) VALUES ($1, $2, 'Giro', 'EUR', 'checking')`,
			args:   []any{tenantA.ID, connectionA},
			// 42501 is insufficient_privilege, which Postgres raises for a
			// WITH CHECK violation of a row level policy.
			wantCode: "42501",
		},
		{
			name:     "a transaction cannot point at the account of another tenant",
			tenant:   tenantB.ID,
			sql:      `INSERT INTO transactions (tenant_id, account_id, source, external_id, status, amount, currency) VALUES ($1, $2, 'provider', 'x', 'booked', 1, 'EUR')`,
			args:     []any{tenantB.ID, accountA},
			wantCode: "23503",
		},
		{
			name:           "the same provider id is booked once",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO transactions (tenant_id, account_id, source, external_id, status, amount, currency) VALUES ($1, $2, 'provider', 'tx-1', 'booked', 1, 'EUR')`,
			args:           []any{tenantA.ID, accountA},
			wantCode:       "23505",
			wantConstraint: "transactions_provider_external_key",
		},
		{
			name:           "a share percent above 100 is refused",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO accounts (tenant_id, connection_id, name, currency, kind, share_percent) VALUES ($1, $2, 'Giro', 'EUR', 'checking', 100.01)`,
			args:           []any{tenantA.ID, connectionA},
			wantCode:       "23514",
			wantConstraint: "accounts_share_percent_range",
		},
		{
			name:     "a provider kind is not an account kind",
			tenant:   tenantA.ID,
			sql:      `INSERT INTO accounts (tenant_id, connection_id, name, currency, kind) VALUES ($1, $2, 'Giro', 'EUR', 'mock')`,
			args:     []any{tenantA.ID, connectionA},
			wantCode: "23514",
		},
		{
			name:     "an account cannot use the connection of another tenant",
			tenant:   tenantB.ID,
			sql:      `INSERT INTO accounts (tenant_id, connection_id, name, currency, kind) VALUES ($1, $2, 'Giro', 'EUR', 'checking')`,
			args:     []any{tenantB.ID, connectionA},
			wantCode: "23503",
		},
		{
			name:           "a provider transaction needs its external id",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO transactions (tenant_id, account_id, source, status, amount, currency) VALUES ($1, $2, 'provider', 'booked', 1, 'EUR')`,
			args:           []any{tenantA.ID, accountA},
			wantCode:       "23514",
			wantConstraint: "transactions_source_external_id",
		},
		{
			name:           "a manual field outside the contract is refused",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO transactions (tenant_id, account_id, source, status, amount, currency, manual_fields) VALUES ($1, $2, 'manual', 'booked', 1, 'EUR', ARRAY['amount'])`,
			args:           []any{tenantA.ID, accountA},
			wantCode:       "23514",
			wantConstraint: "transactions_manual_fields_known",
		},
		{
			name:           "a provider balance exists once per day",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO balances (tenant_id, account_id, amount, currency, as_of, source) VALUES ($1, $2, 1, 'EUR', DATE '2026-12-01', 'provider')`,
			args:           []any{tenantA.ID, accountA},
			wantCode:       "23505",
			wantConstraint: "balances_day_key",
		},
		{
			name:     "a balance cannot point at the account of another tenant",
			tenant:   tenantB.ID,
			sql:      `INSERT INTO balances (tenant_id, account_id, amount, currency, as_of, source) VALUES ($1, $2, 1, 'EUR', DATE '2026-12-02', 'manual')`,
			args:     []any{tenantB.ID, accountA},
			wantCode: "23503",
		},
		{
			name:     "a balance source outside the contract is refused",
			tenant:   tenantA.ID,
			sql:      `INSERT INTO balances (tenant_id, account_id, amount, currency, as_of, source) VALUES ($1, $2, 1, 'EUR', DATE '2026-12-02', 'bank')`,
			args:     []any{tenantA.ID, accountA},
			wantCode: "23514",
		},
		{
			name:     "a sync run cannot point at the connection of another tenant",
			tenant:   tenantB.ID,
			sql:      `INSERT INTO sync_runs (tenant_id, connection_id, started_at) VALUES ($1, $2, now())`,
			args:     []any{tenantB.ID, connectionA},
			wantCode: "23503",
		},
		{
			name:           "an account external id is unique per connection",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO accounts (tenant_id, connection_id, external_id, name, currency, kind) VALUES ($1, $2, 'ext-1', 'A', 'EUR', 'checking'), ($1, $2, 'ext-1', 'B', 'EUR', 'checking')`,
			args:           []any{tenantA.ID, connectionA},
			wantCode:       "23505",
			wantConstraint: "accounts_connection_external_key",
		},
		{
			name:           "an authorisation with only a state hash is refused",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO provider_connections (tenant_id, kind, name, status, auth_state_hash) VALUES ($1, 'enablebanking', 'Bank', 'pending', '\x01')`,
			args:           []any{tenantA.ID},
			wantCode:       "23514",
			wantConstraint: "provider_connections_auth_all_or_none",
		},
		{
			name:           "an authorisation without a bank country is refused",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO provider_connections (tenant_id, kind, name, status, auth_state_hash, auth_state_expires_at, auth_bank_name) VALUES ($1, 'enablebanking', 'Bank', 'pending', '\x01', now(), 'Test Bank')`,
			args:           []any{tenantA.ID},
			wantCode:       "23514",
			wantConstraint: "provider_connections_auth_all_or_none",
		},
		{
			name:           "a bank country must be two upper case letters",
			tenant:         tenantA.ID,
			sql:            `INSERT INTO provider_connections (tenant_id, kind, name, status, auth_state_hash, auth_state_expires_at, auth_bank_name, auth_bank_country) VALUES ($1, 'enablebanking', 'Bank', 'pending', '\x01', now(), 'Test Bank', 'de')`,
			args:           []any{tenantA.ID},
			wantCode:       "23514",
			wantConstraint: "provider_connections_auth_bank_country_format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := asTenant(tt.tenant, tt.sql, tt.args...)

			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				t.Fatalf("error = %v, want a Postgres error", err)
			}

			if pgErr.Code != tt.wantCode {
				t.Errorf("SQLSTATE = %s, want %s (%s)", pgErr.Code, tt.wantCode, pgErr.Message)
			}

			if tt.wantConstraint != "" && pgErr.ConstraintName != tt.wantConstraint {
				t.Errorf("constraint = %q, want %q", pgErr.ConstraintName, tt.wantConstraint)
			}
		})
	}
}

func TestConstraints_pendingConnection(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()

	tenant, _ := e.seedTenant(t)

	tx, err := e.restricted.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenant.ID.String()); err != nil {
		t.Fatalf("set scope: %v", err)
	}

	stmts := []string{
		`INSERT INTO provider_connections (tenant_id, kind, name, status) VALUES ($1, 'enablebanking', 'Bank', 'pending')`,
		`INSERT INTO provider_connections (tenant_id, kind, name, status, auth_state_hash, auth_state_expires_at, auth_bank_name, auth_bank_country) VALUES ($1, 'enablebanking', 'Bank', 'pending', '\x01', now(), 'Test Bank', 'DE')`,
	}

	for _, sql := range stmts {
		if _, err := tx.Exec(ctx, sql, tenant.ID); err != nil {
			t.Errorf("insert %q: %v", sql, err)
		}
	}
}

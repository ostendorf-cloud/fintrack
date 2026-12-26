// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
)

// rows fills the tables of the base migration.
const rows = `
INSERT INTO users (id, issuer, subject, email) VALUES ('01999999-0000-7000-8000-000000000001', 'i', 's', 'a@example.com')
ON CONFLICT DO NOTHING;
INSERT INTO spaces (id, kind, name) VALUES ('01999999-0000-7000-8000-000000000002', 'personal', 'A') ON CONFLICT DO NOTHING;
INSERT INTO space_members (id, space_id, kind, user_id) VALUES ('01999999-0000-7000-8000-000000000003',
  '01999999-0000-7000-8000-000000000002', 'personal', '01999999-0000-7000-8000-000000000001') ON CONFLICT DO NOTHING;
INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES ('01999999-0000-7000-8000-000000000004',
  '01999999-0000-7000-8000-000000000002', '01999999-0000-7000-8000-000000000001', 'a', 'current', 'EUR') ON CONFLICT DO NOTHING;
INSERT INTO bank_connections (id, user_id, bank_name, bank_country) VALUES ('01999999-0000-7000-8000-000000000005',
  '01999999-0000-7000-8000-000000000001', 'Bank', 'DE') ON CONFLICT DO NOTHING;
INSERT INTO sync_runs (id, user_id, bank_connection_id) VALUES ('01999999-0000-7000-8000-000000000006',
  '01999999-0000-7000-8000-000000000001', '01999999-0000-7000-8000-000000000005') ON CONFLICT DO NOTHING;
INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id)
VALUES ('01999999-0000-7000-8000-000000000005', '01999999-0000-7000-8000-000000000002', '01999999-0000-7000-8000-000000000004',
  'k', '2026-01-15', 1, 'EUR', 'r', 'k') ON CONFLICT DO NOTHING;`

func roles(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("..", "..", "build", "postgres", "roles.sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(script)
}

// schema lists what the migrations create: columns, indexes and constraints.
func schema(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	rows, err := conn.QueryContext(t.Context(), `
		SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable || ' ' || coalesce(column_default, '')
		  FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		UNION ALL SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
		UNION ALL SELECT 'constraint ' || conrelid::regclass::text || ' ' || pg_get_constraintdef(oid)
		  FROM pg_constraint WHERE connamespace = 'public'::regnamespace AND conrelid::regclass::text <> 'goose_db_version'
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// Every migration goes up, down and up again, with rows in the tables of the ones before it.
func TestMigrationsUpDownUp(t *testing.T) {
	t.Parallel()
	url := dbtest.New(t)
	conn, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.ExecContext(t.Context(), roles(t)); err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range provider.ListSources() {
		before := schema(t, conn)
		if _, err := provider.ApplyVersion(t.Context(), source.Version, true); err != nil {
			t.Fatalf("up %d: %v", source.Version, err)
		}
		up := schema(t, conn)
		if _, err := conn.ExecContext(t.Context(), rows); err != nil {
			t.Fatalf("insert rows after %d: %v", source.Version, err)
		}
		sql, err := os.ReadFile(filepath.Join("migrations", source.Path))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(sql), "-- +goose Down") {
			continue
		}
		if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err != nil {
			t.Fatalf("down %d: %v", source.Version, err)
		}
		if diff := cmp.Diff(before, schema(t, conn)); diff != "" {
			t.Errorf("down %d does not restore the schema:\n%s", source.Version, diff)
		}
		if _, err := provider.ApplyVersion(t.Context(), source.Version, true); err != nil {
			t.Fatalf("up again %d: %v", source.Version, err)
		}
		if diff := cmp.Diff(up, schema(t, conn)); diff != "" {
			t.Errorf("up again %d differs:\n%s", source.Version, diff)
		}
	}
	// A space that existed before the categories has the starting set.
	var categories int
	if err := conn.QueryRowContext(t.Context(), "SELECT count(*) FROM categories").Scan(&categories); err != nil || categories == 0 {
		t.Errorf("categories of an existing space: %d, %v", categories, err)
	}
	// Migrate on a database that is up to date changes nothing.
	if err := db.Migrate(t.Context(), url, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
}

// A migration that merges late has a lower version than one the database already has.
func TestMigrateAppliesALowerVersionLate(t *testing.T) {
	t.Parallel()
	conn, err := sql.Open("pgx", dbtest.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	logger := slog.New(slog.DiscardHandler)

	files := fstest.MapFS{
		"20260102000000_later.sql": {Data: []byte("-- +goose Up\nCREATE TABLE later (id uuid PRIMARY KEY);\n")},
	}
	if err := db.ApplyMigrations(t.Context(), conn, files, logger); err != nil {
		t.Fatal(err)
	}
	files["20260101000000_earlier.sql"] = &fstest.MapFile{
		Data: []byte("-- +goose Up\nCREATE TABLE earlier (id uuid PRIMARY KEY);\n"),
	}
	if err := db.ApplyMigrations(t.Context(), conn, files, logger); err != nil {
		t.Fatalf("apply the lower version: %v", err)
	}
	var exists bool
	if err := conn.QueryRowContext(t.Context(), "SELECT to_regclass('earlier') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Error("the lower version is not applied")
	}
}

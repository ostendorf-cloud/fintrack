// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

// globalTables have no policy: they hold what is read before the person is known.
var globalTables = []string{"goose_db_version", "login_attempts", "users", "web_sessions"}

func connect(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := db.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func policyTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT c.relname, c.relrowsecurity AND c.relforcerowsecurity
		       AND EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	var name string
	var protected bool
	_, err = pgx.ForEachRow(rows, []any{&name, &protected}, func() error {
		switch {
		case slices.Contains(globalTables, name):
		case !protected:
			t.Errorf("table %s is not on the list of global tables and has no forced row-level security with a policy", name)
		default:
			out = append(out, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEveryTableHasRowLevelSecurity(t *testing.T) {
	t.Parallel()
	if len(policyTables(t, connect(t, dbtest.NewMigrated(t)))) == 0 {
		t.Fatal("no table with a policy")
	}
}

type person struct {
	id, personal, application, connection, account, shared, invitation, category, budget, goal, conversation uuid.UUID
	project, transaction, sharedTransaction                                                                  uuid.UUID
}

func newPerson() person {
	return person{
		id: uuid.New(), personal: uuid.New(), application: uuid.New(), connection: uuid.New(),
		account: uuid.New(), shared: uuid.New(), invitation: uuid.New(), category: uuid.New(), budget: uuid.New(), goal: uuid.New(),
		conversation: uuid.New(), project: uuid.New(), transaction: uuid.New(), sharedTransaction: uuid.New(),
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// seed writes one row into every policy table for a person, as the owner: a private account, and
// with a household also one in the household.
func seed(t *testing.T, owner *pgxpool.Pool, p person, household uuid.UUID) {
	t.Helper()
	exec(t, owner, `INSERT INTO users (id, issuer, subject, email) VALUES ($1, 'i', $2, $2 || '@example.com')`, p.id, p.id.String())
	exec(t, owner, `INSERT INTO spaces (id, kind, name) VALUES ($1, 'personal', 'p')`, p.personal)
	exec(t, owner, `INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), $1, 'personal', $2)`, p.personal, p.id)
	exec(t, owner, `INSERT INTO bank_applications (id, user_id, provider, application_id, private_key, key_id)
		VALUES ($1, $2, 'enablebanking', 'app', 'k', 'k')`, p.application, p.id)
	exec(t, owner, `INSERT INTO bank_connections (id, user_id, bank_application_id, bank_name, bank_country)
		VALUES ($1, $2, $3, 'Bank', 'DE')`, p.connection, p.id, p.application)
	exec(t, owner, `INSERT INTO sync_runs (id, user_id, bank_connection_id) VALUES (gen_random_uuid(), $1, $2)`, p.id, p.connection)
	exec(t, owner, `INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale)
		VALUES (gen_random_uuid(), $1, 'https://push.example.com/a', 'k', 'a', 'en-US')`, p.id)
	exec(t, owner, `INSERT INTO conversations (id, user_id) VALUES ($1, $2)`, p.conversation, p.id)
	exec(t, owner, `INSERT INTO conversation_questions (id, user_id, conversation_id, question, state)
		VALUES (gen_random_uuid(), $1, $2, 'q', 'answered')`, p.id, p.conversation)
	spaces := map[uuid.UUID]uuid.UUID{p.account: p.personal}
	if household != uuid.Nil {
		exec(t, owner, `INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), $1, 'household', $2)`, household, p.id)
		spaces[p.shared] = household
		exec(t, owner, `INSERT INTO household_invitations (id, space_id, email, invited_by, expires_at)
			VALUES ($1, $2, $3, $4, now() + interval '1 day')`, p.invitation, household, p.id.String()+"@invited.example.com", p.id)
	}
	for account, space := range spaces {
		exec(t, owner, `INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES ($1, $2, $3, 'a', 'current', 'EUR')`, account, space, p.id)
		exec(t, owner, `INSERT INTO account_shares (id, space_id, account_id, user_id, percent) VALUES (gen_random_uuid(), $1, $2, $3, 50)`, space, account, p.id)
		exec(t, owner, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, current_date, 1, 'EUR')`, space, account)
		transaction := p.sharedTransaction
		if space == p.personal {
			transaction = p.transaction
		}
		exec(t, owner, `INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id)
			VALUES ($3, $1, $2, 'k', current_date, 1, 'EUR', 'r', 'k')`, space, account, transaction)
		project := uuid.New()
		if space == p.personal {
			project = p.project
		}
		exec(t, owner, `INSERT INTO projects (id, space_id, name) VALUES ($1, $2, 'p')`, project, space)
		exec(t, owner, `INSERT INTO project_transactions (id, space_id, project_id, transaction_id)
			VALUES (gen_random_uuid(), $1, $2, $3)`, space, project, transaction)
		exec(t, owner, `INSERT INTO pending_transactions (id, space_id, account_id, entry_date, amount, currency)
			VALUES (gen_random_uuid(), $1, $2, current_date, 1, 'EUR')`, space, account)
		exec(t, owner, `INSERT INTO imports (id, space_id, account_id, format, inserted) VALUES (gen_random_uuid(), $1, $2, 'csv', 0)`, space, account)
		exec(t, owner, `INSERT INTO csv_mappings (id, space_id, account_id, mapping) VALUES (gen_random_uuid(), $1, $2, '{}')`, space, account)
		category := uuid.New()
		if space == p.personal {
			category = p.category
		}
		exec(t, owner, `INSERT INTO categories (id, space_id, name, kind) VALUES ($1, $2, 'c', 'spending')`, category, space)
		exec(t, owner, `INSERT INTO category_rules (id, space_id, category_id, priority, purpose)
			VALUES (gen_random_uuid(), $1, $2, 1, 'x')`, space, category)
		budget := uuid.New()
		if space == p.personal {
			budget = p.budget
		}
		exec(t, owner, `INSERT INTO budgets (id, space_id, category_id, period, currency) VALUES ($1, $2, $3, 'monthly', 'EUR')`, budget, space, category)
		goal := uuid.New()
		if space == p.personal {
			goal = p.goal
		}
		exec(t, owner, `INSERT INTO budget_limits (id, space_id, budget_id, valid_from, amount)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', 1)`, space, budget)
		exec(t, owner, `INSERT INTO contracts (id, space_id, account_id, name, amount, currency, billing_interval, due_on)
			VALUES (gen_random_uuid(), $1, $2, 'c', 1, 'EUR', 'monthly', current_date)`, space, account)
		exec(t, owner, `INSERT INTO goals (id, space_id, name, amount, currency, account_id)
			VALUES ($1, $2, 'g', 1, 'EUR', $3)`, goal, space, account)
		exec(t, owner, `INSERT INTO contract_rejections (id, space_id, account_id, counterparty_name, amount, currency, billing_interval, last_charge_on)
			VALUES (gen_random_uuid(), $1, $2, 'x', 1, 'EUR', 'monthly', current_date)`, space, account)
		// The household has one switch, whoever is seeded first.
		exec(t, owner, `INSERT INTO ai_spaces (id, space_id, enabled) VALUES (gen_random_uuid(), $1, true) ON CONFLICT (space_id) DO NOTHING`, space)
	}
	exec(t, owner, `INSERT INTO account_links (id, user_id, bank_connection_id, account_id, provider_uid)
		VALUES (gen_random_uuid(), $1, $2, $3, 'uid')`, p.id, p.connection, p.account)
}

// as runs one statement as the person, or without one for uuid.Nil, and rolls it back.
func as(t *testing.T, app *pgxpool.Pool, user uuid.UUID, sql string, args ...any) (affected int64, err error) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if user != uuid.Nil {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", user.String()); err != nil {
			t.Fatal(err)
		}
	}
	tag, err := tx.Exec(ctx, sql, args...)
	return tag.RowsAffected(), err
}

func denied(err error) bool {
	var pgErr *pgconn.PgError
	// insufficient_privilege covers a missing grant and a row that breaks a policy.
	return errors.As(err, &pgErr) && pgErr.Code == "42501"
}

// TestPolicies fills two people with one shared household and a stranger, and asks every policy
// table with queries that have no filter.
func TestPolicies(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	if err := db.CheckRole(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckRole(t.Context(), owner); err == nil {
		t.Fatal("the owner passes the check of the role")
	}

	household := uuid.New()
	exec(t, owner, `INSERT INTO spaces (id, kind, name) VALUES ($1, 'household', 'h')`, household)
	anna, ben, stranger := newPerson(), newPerson(), newPerson()
	seed(t, owner, anna, household)
	seed(t, owner, ben, household)
	seed(t, owner, stranger, uuid.Nil)

	// The rows each person may see, per table.
	want := map[string]map[uuid.UUID]int64{
		"spaces":                 {anna.id: 2, ben.id: 2, stranger.id: 1},
		"space_members":          {anna.id: 3, ben.id: 3, stranger.id: 1},
		"household_invitations":  {anna.id: 2, ben.id: 2},
		"bank_applications":      {anna.id: 1, ben.id: 1, stranger.id: 1},
		"bank_connections":       {anna.id: 1, ben.id: 1, stranger.id: 1},
		"sync_runs":              {anna.id: 1, ben.id: 1, stranger.id: 1},
		"account_links":          {anna.id: 1, ben.id: 1, stranger.id: 1},
		"push_subscriptions":     {anna.id: 1, ben.id: 1, stranger.id: 1},
		"conversations":          {anna.id: 1, ben.id: 1, stranger.id: 1},
		"conversation_questions": {anna.id: 1, ben.id: 1, stranger.id: 1},
		// The own private account and the two of the household.
		"accounts":             {anna.id: 3, ben.id: 3, stranger.id: 1},
		"account_shares":       {anna.id: 3, ben.id: 3, stranger.id: 1},
		"balances":             {anna.id: 3, ben.id: 3, stranger.id: 1},
		"transactions":         {anna.id: 3, ben.id: 3, stranger.id: 1},
		"pending_transactions": {anna.id: 3, ben.id: 3, stranger.id: 1},
		"imports":              {anna.id: 3, ben.id: 3, stranger.id: 1},
		"csv_mappings":         {anna.id: 3, ben.id: 3, stranger.id: 1},
		// One per account of the seed.
		"categories":     {anna.id: 3, ben.id: 3, stranger.id: 1},
		"category_rules": {anna.id: 3, ben.id: 3, stranger.id: 1},

		"budgets":              {anna.id: 3, ben.id: 3, stranger.id: 1},
		"goals":                {anna.id: 3, ben.id: 3, stranger.id: 1},
		"budget_limits":        {anna.id: 3, ben.id: 3, stranger.id: 1},
		"projects":             {anna.id: 3, ben.id: 3, stranger.id: 1},
		"project_transactions": {anna.id: 3, ben.id: 3, stranger.id: 1},
		"contracts":            {anna.id: 3, ben.id: 3, stranger.id: 1},
		"contract_rejections":  {anna.id: 3, ben.id: 3, stranger.id: 1},
		// One per space.
		"ai_spaces": {anna.id: 2, ben.id: 2, stranger.id: 1},
	}
	for _, table := range policyTables(t, owner) {
		if want[table] == nil {
			t.Errorf("no expectation for the table %s", table)
			continue
		}
		var total int64
		if err := owner.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&total); err != nil {
			t.Fatal(err)
		}
		for _, user := range []uuid.UUID{anna.id, ben.id, stranger.id, uuid.Nil} {
			visible := want[table][user]
			noFilter := map[string]string{
				"read":   "SELECT 1 FROM " + table,
				"update": "UPDATE " + table + " SET updated_at = now()",
				"delete": "DELETE FROM " + table,
			}
			for what, sql := range noFilter {
				n, err := as(t, app, user, sql)
				// A table without the grant refuses the statement, and a delete of rows that others
				// refer to fails on the foreign key after the policy chose them.
				var pgErr *pgconn.PgError
				switch {
				case denied(err):
				case what == "delete" && errors.As(err, &pgErr) && pgErr.Code == "23503":
					if visible == 0 {
						t.Errorf("%s: a person without rows reached some: %v", table, err)
					}
				case err != nil:
					t.Errorf("%s %s: %v", what, table, err)
				case what != "delete" && n != visible:
					t.Errorf("%s %s: %d rows of %d, want %d", what, table, n, total, visible)
				case what == "delete" && n > visible:
					t.Errorf("%s %s: %d rows, at most %d", what, table, n, visible)
				}
			}
		}
	}

	t.Run("insert for another person", func(t *testing.T) {
		statements := map[string][]any{
			`INSERT INTO spaces (id, kind, name) VALUES (gen_random_uuid(), 'personal', 'x')`:                                                                                                                              nil,
			`INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), $1, 'household', $2)`:                                                                                                      {household, stranger.id},
			`INSERT INTO household_invitations (id, space_id, email, invited_by, expires_at) VALUES (gen_random_uuid(), $1, 'x@example.com', $2, now())`:                                                                   {household, stranger.id},
			`INSERT INTO bank_applications (id, user_id, provider, application_id, private_key, key_id) VALUES (gen_random_uuid(), $1, 'enablebanking', 'x', 'k', 'k')`:                                                    {anna.id},
			`INSERT INTO bank_connections (id, user_id, bank_name, bank_country) VALUES (gen_random_uuid(), $1, 'x', 'DE')`:                                                                                                {anna.id},
			`INSERT INTO sync_runs (id, user_id, bank_connection_id, state) VALUES (gen_random_uuid(), $1, $2, 'failed')`:                                                                                                  {anna.id, anna.connection},
			`INSERT INTO account_links (id, user_id, bank_connection_id, account_id, provider_uid) VALUES (gen_random_uuid(), $1, $2, $3, 'x')`:                                                                            {anna.id, anna.connection, anna.shared},
			`INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES (gen_random_uuid(), $1, $2, 'x', 'current', 'EUR')`:                                                                              {anna.personal, anna.id},
			`INSERT INTO account_shares (id, space_id, account_id, user_id, percent) VALUES (gen_random_uuid(), $1, $2, $3, 1)`:                                                                                            {anna.personal, anna.account, stranger.id},
			`INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, '2000-01-01', 1, 'EUR')`:                                                                          {anna.personal, anna.account},
			`INSERT INTO pending_transactions (id, space_id, account_id, entry_date, amount, currency) VALUES (gen_random_uuid(), $1, $2, current_date, 1, 'EUR')`:                                                         {anna.personal, anna.account},
			`INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id) VALUES (gen_random_uuid(), $1, $2, 'x', current_date, 1, 'EUR', 'r', 'k')`:               {anna.personal, anna.account},
			`INSERT INTO imports (id, space_id, account_id, format, inserted) VALUES (gen_random_uuid(), $1, $2, 'csv', 0)`:                                                                                                {anna.personal, anna.account},
			`INSERT INTO csv_mappings (id, space_id, account_id, mapping) VALUES (gen_random_uuid(), $1, $2, '{}')`:                                                                                                        {anna.personal, anna.account},
			`INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale) VALUES (gen_random_uuid(), $1, 'https://push.example.com/x', 'k', 'a', 'en-US')`:                                                 {anna.id},
			`INSERT INTO categories (id, space_id, name, kind) VALUES (gen_random_uuid(), $1, 'x', 'spending')`:                                                                                                            {anna.personal},
			`INSERT INTO category_rules (id, space_id, category_id, priority, purpose) VALUES (gen_random_uuid(), $1, $2, 1, 'x')`:                                                                                         {anna.personal, anna.category},
			`INSERT INTO contracts (id, space_id, account_id, name, amount, currency, billing_interval, due_on) VALUES (gen_random_uuid(), $1, $2, 'x', 1, 'EUR', 'monthly', current_date)`:                                {anna.personal, anna.account},
			`INSERT INTO contract_rejections (id, space_id, account_id, counterparty_name, amount, currency, billing_interval, last_charge_on) VALUES (gen_random_uuid(), $1, $2, 'x', 1, 'EUR', 'monthly', current_date)`: {anna.personal, anna.account},
			`INSERT INTO ai_spaces (id, space_id, enabled) VALUES (gen_random_uuid(), $1, true)`:                                                                                                                           {anna.personal},
		}
		statements[`INSERT INTO conversations (id, user_id) VALUES (gen_random_uuid(), $1)`] = []any{anna.id}
		statements[`INSERT INTO conversation_questions (id, user_id, conversation_id, question, state) VALUES (gen_random_uuid(), $1, $2, 'x', 'answered')`] = []any{anna.id, anna.conversation}
		statements[`INSERT INTO budgets (id, space_id, category_id, period, currency) VALUES (gen_random_uuid(), $1, $2, 'yearly', 'EUR')`] = []any{anna.personal, anna.category}
		statements[`INSERT INTO budget_limits (id, space_id, budget_id, valid_from, amount) VALUES (gen_random_uuid(), $1, $2, '2000-01-01', 1)`] = []any{anna.personal, anna.budget}
		statements[`INSERT INTO goals (id, space_id, name, amount, currency, saved_amount) VALUES (gen_random_uuid(), $1, 'g', 1, 'EUR', 0)`] = []any{anna.personal}
		for sql, args := range statements {
			if _, err := as(t, app, stranger.id, sql, args...); !denied(err) {
				t.Errorf("%s: got %v, want a refusal", sql, err)
			}
		}
		statements[`INSERT INTO projects (id, space_id, name) VALUES (gen_random_uuid(), $1, 'p')`] = []any{anna.personal}
		statements[`INSERT INTO project_transactions (id, space_id, project_id, transaction_id) VALUES (gen_random_uuid(), $1, $2, $3)`] = []any{anna.personal, anna.project, anna.sharedTransaction}
		if len(statements) != len(want) {
			t.Errorf("%d inserts for %d tables", len(statements), len(want))
		}
	})

	t.Run("a household member reaches no private row", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM accounts WHERE id = $1`, `SELECT 1 FROM transactions WHERE account_id = $1`,
			`UPDATE transactions SET purpose = 'x' WHERE account_id = $1`, `DELETE FROM balances WHERE account_id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.account); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
		if n, err := as(t, app, ben.id, `SELECT 1 FROM ai_spaces WHERE space_id = $1`, anna.personal); err != nil || n != 0 {
			t.Errorf("the switch of a personal space: %d rows, %v", n, err)
		}
		// Taking over an account of the household fails on the key of its manager.
		if _, err := as(t, app, ben.id, `UPDATE accounts SET space_id = $1 WHERE id = $2`, ben.personal, anna.shared); err == nil {
			t.Error("a member moved the account of another into the own space")
		}
	})

	t.Run("a household member reaches no private project", func(t *testing.T) {
		// Ben sees the transaction of the household, and not that the project of Anna holds it.
		exec(t, owner, `INSERT INTO project_transactions (id, space_id, project_id, transaction_id)
			VALUES (gen_random_uuid(), $1, $2, $3)`, anna.personal, anna.project, anna.sharedTransaction)
		for _, sql := range []string{
			`SELECT 1 FROM projects WHERE id = $1`, `SELECT 1 FROM project_transactions WHERE project_id = $1`,
			`UPDATE projects SET name = 'x' WHERE id = $1`, `UPDATE project_transactions SET updated_at = now() WHERE project_id = $1`,
			`DELETE FROM project_transactions WHERE project_id = $1`, `DELETE FROM projects WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.project); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
	})

	t.Run("a household member reaches no private goal", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM goals WHERE id = $1`, `UPDATE goals SET amount = 2 WHERE id = $1`, `DELETE FROM goals WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.goal); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
	})

	t.Run("a household member reaches no private budget", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM budgets WHERE id = $1`, `SELECT 1 FROM budget_limits WHERE budget_id = $1`,
			`UPDATE budget_limits SET amount = 2 WHERE budget_id = $1`, `DELETE FROM budgets WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.budget); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
	})

	t.Run("a household member reaches no conversation of another", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM conversations WHERE id = $1`, `SELECT 1 FROM conversation_questions WHERE conversation_id = $1`,
			`UPDATE conversation_questions SET question = 'x' WHERE conversation_id = $1`, `DELETE FROM conversations WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.conversation); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
		// Under the own ID the question of another conversation has no conversation to belong to.
		if _, err := as(t, app, ben.id, `INSERT INTO conversation_questions (id, user_id, conversation_id, question, state)
			VALUES (gen_random_uuid(), $1, $2, 'x', 'answered')`, ben.id, anna.conversation); err == nil {
			t.Error("a member put a question into the conversation of another")
		}
	})

	t.Run("nobody joins or leaves a space by hand", func(t *testing.T) {
		for _, sql := range []string{
			`INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), '` + household.String() + `', 'household', '` + stranger.id.String() + `')`,
			`DELETE FROM space_members`, `UPDATE space_members SET kind = kind`, `DELETE FROM spaces`,
			`UPDATE spaces SET kind = 'personal'`,
		} {
			if _, err := as(t, app, stranger.id, sql); !denied(err) {
				t.Errorf("%s: got %v, want a refusal", sql, err)
			}
		}
	})

	t.Run("the functions of the categories", func(t *testing.T) {
		if _, err := as(t, app, anna.id, `SELECT cashflut_add_default_categories($1, 'personal')`, anna.personal); !denied(err) {
			t.Errorf("the server may add the starting set: %v", err)
		}
		exec(t, owner, `UPDATE accounts SET iban = 'DE89 3704 0044 0532 0130 00' WHERE id = $1`, anna.account)
		exec(t, owner, `UPDATE transactions SET counterparty_iban = 'de89370400440532013000' WHERE account_id = $1`, anna.shared)
		for user, want := range map[uuid.UUID]int64{anna.id: 1, ben.id: 1, stranger.id: 0, uuid.Nil: 0} {
			n, err := as(t, app, user, `SELECT cashflut_household_contributions($1)`, household)
			if err != nil || n != want {
				t.Errorf("contributions seen: %d, want %d, %v", n, want, err)
			}
		}
	})

	t.Run("the functions of the suggestions", func(t *testing.T) {
		reserve := `SELECT 1 WHERE cashflut_reserve_ai_tokens($1, current_date, $2, 100)`
		for _, c := range []struct {
			name          string
			user, space   uuid.UUID
			tokens, wantN int64
		}{
			{"a member", anna.id, household, 10, 1},
			{"the own space", anna.id, anna.personal, 10, 1},
			{"the space of another", ben.id, anna.personal, 10, 0},
			{"a stranger", stranger.id, household, 10, 0},
			{"nobody", uuid.Nil, household, 10, 0},
			{"more than the budget", anna.id, household, 101, 0},
			{"no tokens", anna.id, household, 0, 0},
		} {
			if n, err := as(t, app, c.user, reserve, c.space, c.tokens); err != nil || n != c.wantN {
				t.Errorf("%s: %d, want %d, %v", c.name, n, c.wantN, err)
			}
		}
		// The sum covers the spaces the caller does not see, and the budget with it.
		exec(t, owner, `UPDATE ai_spaces SET used_on = current_date, used_tokens = 30`)
		var used int64
		if err := app.QueryRow(t.Context(), `SELECT cashflut_ai_tokens_used(current_date)`).Scan(&used); err != nil || used != 120 {
			t.Errorf("%d tokens of four spaces, %v", used, err)
		}
		if n, err := as(t, app, stranger.id, reserve, stranger.personal, int64(1)); err != nil || n != 0 {
			t.Errorf("over the budget of the installation: %d, %v", n, err)
		}
	})

	t.Run("the view of the statistics", func(t *testing.T) {
		// Every account has one transaction, and its manager a share of 50 % of it. A private one is
		// only in the view person of its owner.
		own := `SELECT 1 FROM counted_transactions v JOIN transactions t ON t.id = v.transaction_id WHERE t.account_id = $1`
		for user, want := range map[uuid.UUID]int64{anna.id: 1, ben.id: 0, stranger.id: 0, uuid.Nil: 0} {
			if n, err := as(t, app, user, own, anna.account); err != nil || n != want {
				t.Errorf("rows of a private account: %d, want %d, %v", n, want, err)
			}
		}
		// Two household accounts with one transaction each: a member gets rows of both members, the
		// share of the own account in the view person and both in the view household.
		for user, want := range map[uuid.UUID]int64{anna.id: 6, ben.id: 6, stranger.id: 0, uuid.Nil: 0} {
			sql := `SELECT 1 FROM counted_transactions v JOIN transactions t ON t.id = v.transaction_id WHERE t.space_id = $1`
			if n, err := as(t, app, user, sql, household); err != nil || n != want {
				t.Errorf("rows of the household: %d, want %d, %v", n, want, err)
			}
		}
		for user, want := range map[uuid.UUID]int64{anna.id: 7, ben.id: 7, stranger.id: 1, uuid.Nil: 0} {
			if n, err := as(t, app, user, `SELECT 1 FROM counted_transactions`); err != nil || n != want {
				t.Errorf("rows in all: %d, want %d, %v", n, want, err)
			}
		}
	})

	t.Run("the setting does not stay on the connection", func(t *testing.T) {
		if _, err := as(t, app, anna.id, "SELECT 1"); err != nil {
			t.Fatal(err)
		}
		for i := range 5 {
			var n int
			if err := app.QueryRow(t.Context(), "SELECT count(*) FROM accounts").Scan(&n); err != nil || n != 0 {
				t.Fatal("rows without a person: " + strconv.Itoa(i) + " " + strconv.Itoa(n))
			}
		}
	})
}

// A view runs with the rights of its owner unless it says otherwise, which bypasses row-level
// security.
func TestEveryViewRunsAsItsCaller(t *testing.T) {
	t.Parallel()
	pool := connect(t, dbtest.NewMigrated(t))
	rows, err := pool.Query(t.Context(), `
		SELECT c.relname, c.relkind = 'v' AND COALESCE('security_invoker=true' = ANY(c.reloptions), false)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('v', 'm') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	var invoker bool
	views := 0
	_, err = pgx.ForEachRow(rows, []any{&name, &invoker}, func() error {
		views++
		if !invoker {
			t.Errorf("view %s does not have security_invoker", name)
		}
		return nil
	})
	if err != nil || views == 0 {
		t.Fatalf("%d views, %v", views, err)
	}
}

// A second read of transactions, joined by id, made the statistics slow under row-level security.
func TestCountedTransactionsReadsTransactionsOncePerView(t *testing.T) {
	t.Parallel()
	app := connect(t, dbtest.AppURL(t, dbtest.NewMigrated(t)))
	for _, view := range []string{"person", "household"} {
		var plan string
		err := app.QueryRow(t.Context(), "EXPLAIN (FORMAT JSON) SELECT * FROM counted_transactions WHERE view = '"+view+"'").Scan(&plan)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(plan, `"Relation Name": "transactions"`); n != 1 {
			t.Errorf("view %s reads transactions %d times, want 1:\n%s", view, n, plan)
		}
	}
}

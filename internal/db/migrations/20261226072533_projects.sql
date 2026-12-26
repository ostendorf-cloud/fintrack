-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- Spending of a space that belongs together, for example a holiday. What it costs is computed from
-- counted_transactions on each read. The budget is separate from the budgets per category.
CREATE TABLE projects (
    id              uuid PRIMARY KEY,
    space_id        uuid NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    name            text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 100),
    starts_on       date,
    ends_on         date,
    budget_amount   numeric(19, 4) CHECK (budget_amount > 0),
    budget_currency text CHECK (budget_currency ~ '^[A-Z]{3}$'),
    closed_at       timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_on >= starts_on),
    CHECK (num_nulls(budget_amount, budget_currency) IN (0, 2)),
    UNIQUE (space_id, id)
);

-- A transaction is in at most one project of a space. It is not bound to that space: a personal
-- project can hold a transaction of a household account. A read shows it only while the project may
-- hold it.
CREATE TABLE project_transactions (
    id             uuid PRIMARY KEY,
    space_id       uuid NOT NULL,
    project_id     uuid NOT NULL,
    transaction_id uuid NOT NULL REFERENCES transactions (id) ON DELETE CASCADE,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, transaction_id),
    FOREIGN KEY (space_id, project_id) REFERENCES projects (space_id, id) ON DELETE CASCADE
);
CREATE INDEX project_transactions_project_idx ON project_transactions (space_id, project_id);
CREATE INDEX project_transactions_transaction_idx ON project_transactions (transaction_id);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['projects', 'project_transactions'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY member ON %I USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()))',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down

DROP TABLE project_transactions, projects;

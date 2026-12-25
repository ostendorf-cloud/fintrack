-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

ALTER TABLE accounts DROP CONSTRAINT accounts_kind_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_kind_check
    CHECK (kind IN ('current', 'savings', 'card', 'loan', 'cash', 'other'));

CREATE TABLE imports (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL,
    account_id uuid NOT NULL,
    format     text NOT NULL CHECK (format IN ('csv', 'camt053')),
    inserted   integer NOT NULL CHECK (inserted >= 0),
    first_date date,
    last_date  date,
    undone_at  timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id, id),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX imports_account_idx ON imports (space_id, account_id);

CREATE TABLE csv_mappings (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL,
    account_id uuid NOT NULL UNIQUE,
    mapping    jsonb NOT NULL CHECK (jsonb_typeof(mapping) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX csv_mappings_account_idx ON csv_mappings (space_id, account_id);

ALTER TABLE transactions
    ADD COLUMN source text NOT NULL DEFAULT 'bank' CHECK (source IN ('bank', 'import', 'manual')),
    ADD COLUMN import_id uuid,
    -- The source key of the bank entry that this imported row stands for.
    ADD COLUMN matched_key text,
    ADD CONSTRAINT transactions_import_check CHECK ((source = 'import') = (import_id IS NOT NULL)),
    ADD CONSTRAINT transactions_matched_check CHECK (matched_key IS NULL OR source = 'import'),
    ADD CONSTRAINT transactions_import_fkey FOREIGN KEY (account_id, import_id) REFERENCES imports (account_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT transactions_matched_key UNIQUE (account_id, matched_key);
CREATE INDEX transactions_import_idx ON transactions (account_id, import_id);

ALTER TABLE balances
    ADD COLUMN import_id uuid,
    ADD CONSTRAINT balances_import_fkey FOREIGN KEY (account_id, import_id) REFERENCES imports (account_id, id) ON DELETE CASCADE;
CREATE INDEX balances_import_idx ON balances (account_id, import_id);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['imports', 'csv_mappings'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY member ON %I USING (space_id IN (SELECT fintrack_current_spaces())) WITH CHECK (space_id IN (SELECT fintrack_current_spaces()))',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down

ALTER TABLE balances DROP COLUMN import_id;
ALTER TABLE transactions DROP COLUMN matched_key, DROP COLUMN import_id, DROP COLUMN source;
DROP TABLE csv_mappings, imports;
UPDATE accounts SET kind = 'other' WHERE kind = 'cash';
ALTER TABLE accounts DROP CONSTRAINT accounts_kind_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_kind_check
    CHECK (kind IN ('current', 'savings', 'card', 'loan', 'other'));

-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The contracts a person confirmed or entered. amount and due_on are the values as entered: the
-- current ones are followed from the transactions on each read and are not stored. A contract with
-- renewal_months renews itself by that many months after ends_on.
CREATE TABLE contracts (
    id                uuid PRIMARY KEY,
    space_id          uuid NOT NULL,
    account_id        uuid NOT NULL,
    name              text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 100),
    amount            numeric(19, 4) NOT NULL CHECK (amount > 0),
    currency          text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    billing_interval  text NOT NULL CHECK (billing_interval IN ('monthly', 'quarterly', 'yearly')),
    due_on            date NOT NULL,
    notice_count      integer CHECK (notice_count BETWEEN 1 AND 365),
    notice_unit       text CHECK (notice_unit IN ('day', 'week', 'month')),
    ends_on           date,
    renewal_months    integer CHECK (renewal_months BETWEEN 1 AND 120),
    price_note        text NOT NULL DEFAULT '' CHECK (char_length(price_note) <= 1000),
    is_saving         boolean NOT NULL DEFAULT false,
    counterparty_name text NOT NULL DEFAULT '',
    counterparty_iban text NOT NULL DEFAULT '' CHECK (counterparty_iban ~ '^[A-Z0-9]*$'),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(notice_count, notice_unit) IN (0, 2)),
    CHECK (renewal_months IS NULL OR ends_on IS NOT NULL),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX contracts_account_idx ON contracts (space_id, account_id);

-- The suggestions a person rejected. The row describes the series, so that it stays away when new
-- payments arrive.
CREATE TABLE contract_rejections (
    id                uuid PRIMARY KEY,
    space_id          uuid NOT NULL,
    account_id        uuid NOT NULL,
    counterparty_name text NOT NULL DEFAULT '',
    counterparty_iban text NOT NULL DEFAULT '' CHECK (counterparty_iban ~ '^[A-Z0-9]*$'),
    amount            numeric(19, 4) NOT NULL CHECK (amount > 0),
    currency          text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    billing_interval  text NOT NULL CHECK (billing_interval IN ('monthly', 'quarterly', 'yearly')),
    last_charge_on    date NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (counterparty_name <> '' OR counterparty_iban <> ''),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX contract_rejections_account_idx ON contract_rejections (space_id, account_id);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['contracts', 'contract_rejections'] LOOP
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

DROP TABLE contract_rejections, contracts;

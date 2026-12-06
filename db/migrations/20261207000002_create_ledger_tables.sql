-- migrate:up

-- Every table carries tenant_id and a policy on the app.tenant_id setting.
-- A (tenant_id, id) unique key backs each composite foreign key, so a row can
-- never point at a row of another tenant.

-- A connection links one provider to the tenant. The provider kind lives here,
-- never on the account.
CREATE TABLE provider_connections (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          uuid NOT NULL REFERENCES tenants (id),
    kind               text NOT NULL CHECK (kind IN ('mock', 'manual', 'balance_only', 'file_import', 'enablebanking', 'paypal')),
    name               text NOT NULL CHECK (name <> ''),
    status             text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expiring', 'expired', 'error')),
    -- Null for a kind without a consent.
    consent_expires_at timestamptz,
    last_synced_at     timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);

CREATE TABLE accounts (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants (id),
    connection_id uuid NOT NULL,
    name          text NOT NULL CHECK (name <> ''),
    currency      char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    kind          text NOT NULL CHECK (kind IN ('checking', 'savings', 'card', 'depot', 'wallet', 'prepaid', 'cash', 'other')),
    share_percent numeric(5, 2) NOT NULL DEFAULT 100 CONSTRAINT accounts_share_percent_range CHECK (share_percent >= 0.01 AND share_percent <= 100),
    archived      boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES provider_connections (tenant_id, id)
);

CREATE TABLE categories (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    name       text NOT NULL CHECK (name <> ''),
    parent_id  uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, parent_id) REFERENCES categories (tenant_id, id)
);

CREATE TABLE projects (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    name       text NOT NULL CHECK (name <> ''),
    -- Exact decimal, never a float. Null means no budget.
    budget     numeric CHECK (budget IS NULL OR budget >= 0),
    currency   char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    archived   boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);

CREATE TABLE rules (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    match       jsonb NOT NULL DEFAULT '{}'::jsonb,
    category_id uuid,
    project_id  uuid,
    tax_year    integer,
    tax_note    text NOT NULL DEFAULT '',
    priority    integer NOT NULL DEFAULT 100,
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, category_id) REFERENCES categories (tenant_id, id),
    FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id)
);

CREATE TABLE transactions (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        uuid NOT NULL REFERENCES tenants (id),
    account_id       uuid NOT NULL,
    source           text NOT NULL CHECK (source IN ('provider', 'manual')),
    -- The provider's own id for the row. With the account it keys the ledger,
    -- so a repeated sync never books a transaction twice. A manual row has none.
    external_id      text CHECK (external_id <> ''),
    status           text NOT NULL CHECK (status IN ('booked', 'pending')),
    amount           numeric NOT NULL,
    currency         char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    creditor         text NOT NULL DEFAULT '',
    debtor           text NOT NULL DEFAULT '',
    remittance       text NOT NULL DEFAULT '',
    bank_code        text NOT NULL DEFAULT '',
    booking_date     date,
    value_date       date,
    category_id      uuid,
    project_id       uuid,
    tax_year         integer,
    tax_note         text NOT NULL DEFAULT '',
    -- The fields a user set by hand. A rule never overwrites them.
    manual_fields    text[] NOT NULL DEFAULT '{}' CONSTRAINT transactions_manual_fields_known CHECK (manual_fields <@ ARRAY['category_id', 'project_id', 'tax_flag']),
    -- The provider payload as received, kept so a remapping needs no new call.
    raw_payload      jsonb,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CONSTRAINT transactions_source_external_id CHECK ((source = 'manual') = (external_id IS NULL)),
    CONSTRAINT transactions_provider_external_key UNIQUE (tenant_id, account_id, external_id),
    FOREIGN KEY (tenant_id, account_id) REFERENCES accounts (tenant_id, id),
    FOREIGN KEY (tenant_id, category_id) REFERENCES categories (tenant_id, id),
    -- Deleting a project unassigns its transactions. The column list keeps
    -- tenant_id, which is NOT NULL, out of the SET NULL.
    FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id) ON DELETE SET NULL (project_id)
);

CREATE INDEX transactions_booking_date_idx ON transactions (tenant_id, booking_date DESC);

ALTER TABLE provider_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE provider_connections FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON provider_connections
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE accounts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON accounts
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE categories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON categories
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE projects FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON projects
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE rules FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON rules
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE transactions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON transactions
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- migrate:down

DROP TABLE transactions;
DROP TABLE rules;
DROP TABLE projects;
DROP TABLE categories;
DROP TABLE accounts;
DROP TABLE provider_connections;

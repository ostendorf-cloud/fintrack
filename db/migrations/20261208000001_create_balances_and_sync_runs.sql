-- migrate:up

-- The provider's own id for an account. A manual account has none. With the
-- connection it keys the account, so a repeated sync finds the row again.
ALTER TABLE accounts
    ADD COLUMN external_id text CONSTRAINT accounts_external_id_not_empty CHECK (external_id <> ''),
    -- Where the next transaction fetch resumes. It is opaque to the database
    -- and empty before the first sync.
    ADD COLUMN sync_cursor text NOT NULL DEFAULT '',
    ADD CONSTRAINT accounts_connection_external_key UNIQUE (tenant_id, connection_id, external_id);

-- A balance on one day. A provider writes one per day and account. The user
-- writes them for a manual or balance only account.
CREATE TABLE balances (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    account_id uuid NOT NULL,
    amount     numeric NOT NULL,
    currency   char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    as_of      date NOT NULL,
    source     text NOT NULL CHECK (source IN ('provider', 'manual')),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CONSTRAINT balances_day_key UNIQUE (tenant_id, account_id, as_of, source),
    FOREIGN KEY (tenant_id, account_id) REFERENCES accounts (tenant_id, id)
);

-- One row per sync call. The rows back the limit of four calls in 24 hours
-- and tell a second call that one is still running.
CREATE TABLE sync_runs (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants (id),
    connection_id uuid NOT NULL,
    started_at    timestamptz NOT NULL,
    finished_at   timestamptz,
    status        text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'failed')),
    -- A short code, never the text of a provider error.
    error_code    text NOT NULL DEFAULT '',
    inserted      integer NOT NULL DEFAULT 0,
    updated       integer NOT NULL DEFAULT 0,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES provider_connections (tenant_id, id)
);

CREATE INDEX sync_runs_connection_idx ON sync_runs (tenant_id, connection_id, started_at DESC);

ALTER TABLE balances ENABLE ROW LEVEL SECURITY;
ALTER TABLE balances FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON balances
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE sync_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE sync_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sync_runs
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- migrate:down

DROP TABLE sync_runs;
DROP TABLE balances;

ALTER TABLE accounts
    DROP CONSTRAINT accounts_connection_external_key,
    DROP COLUMN sync_cursor,
    DROP COLUMN external_id;

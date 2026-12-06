-- migrate:up

-- gen_random_uuid() is built in since Postgres 13, so no extension is needed.

CREATE TABLE tenants (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL CHECK (name <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- A tenant row is visible and writable only inside its own scope. The
-- operator command sets the scope to the new id first, then inserts the row.
ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants
    USING (id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- users are the login identities. The registration is disabled, so a row
-- only comes from `fintrack operator create`.
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenants (id),
    email         text NOT NULL CONSTRAINT users_email_lowercase CHECK (email = lower(email) AND email <> ''),
    password_hash text NOT NULL CHECK (password_hash <> ''),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_key UNIQUE (email)
);

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON users
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- A login knows an email and no tenant yet. This policy exposes the one row
-- of that email to a transaction that set app.login_email, and nothing else.
CREATE POLICY login_lookup ON users FOR SELECT
    USING (email = NULLIF(current_setting('app.login_email', true), ''));

-- migrate:down

DROP TABLE users;
DROP TABLE tenants;

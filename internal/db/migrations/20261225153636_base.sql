-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The server reads and writes through the role fintrack_app, which owns nothing and does not bypass
-- row-level security. The role is made by the operator. The role that runs this migration owns the
-- tables and the SECURITY DEFINER functions, which therefore have to bypass the policies.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = current_user AND (rolsuper OR rolbypassrls)) THEN
        RAISE EXCEPTION 'the migration role % needs SUPERUSER or BYPASSRLS', current_user;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'fintrack_app') THEN
        RAISE EXCEPTION 'the role fintrack_app does not exist: create it first';
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE users (
    id         uuid PRIMARY KEY,
    issuer     text NOT NULL CHECK (issuer ~ '\S'),
    subject    text NOT NULL CHECK (subject ~ '\S'),
    email      text NOT NULL,
    name       text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);

CREATE TABLE web_sessions (
    id         uuid PRIMARY KEY,
    token_hash bytea NOT NULL UNIQUE,
    user_id    uuid NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX web_sessions_user_idx ON web_sessions (user_id);

CREATE TABLE login_attempts (
    state_hash  bytea PRIMARY KEY,
    nonce_hash  bytea NOT NULL,
    cookie_hash bytea NOT NULL,
    locale      text NOT NULL CHECK (locale IN ('en-US', 'de-DE')),
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE spaces (
    id         uuid PRIMARY KEY,
    kind       text NOT NULL CHECK (kind IN ('personal', 'household')),
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, kind)
);

CREATE TABLE space_members (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('personal', 'household')),
    user_id    uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, user_id),
    -- One personal space and at most one household per person.
    UNIQUE (user_id, kind),
    FOREIGN KEY (space_id, kind) REFERENCES spaces (id, kind)
);
CREATE INDEX space_members_space_idx ON space_members (space_id, kind);

CREATE TABLE household_invitations (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    email      text NOT NULL CHECK (email = lower(email)),
    invited_by uuid NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL,
    state      text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'accepted', 'declined', 'withdrawn')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX household_invitations_open_idx ON household_invitations (space_id, email) WHERE state = 'open';
CREATE INDEX household_invitations_space_idx ON household_invitations (space_id, created_at DESC, id);
CREATE INDEX household_invitations_email_idx ON household_invitations (email);
CREATE INDEX household_invitations_invited_by_idx ON household_invitations (invited_by);

CREATE TABLE bank_applications (
    id             uuid PRIMARY KEY,
    user_id        uuid NOT NULL REFERENCES users (id),
    provider       text NOT NULL CHECK (provider IN ('enablebanking')),
    application_id text NOT NULL,
    private_key    bytea NOT NULL,
    key_id         text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, provider),
    UNIQUE (user_id, id)
);

CREATE TABLE bank_connections (
    id                    uuid PRIMARY KEY,
    user_id               uuid NOT NULL REFERENCES users (id),
    bank_application_id   uuid,
    bank_name             text NOT NULL,
    bank_country          text NOT NULL CHECK (bank_country ~ '^[A-Z]{2}$'),
    state                 text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'active', 'expired', 'revoked')),
    session_id            bytea,
    key_id                text,
    consent_expires_at    timestamptz,
    last_synced_at        timestamptz,
    auth_state_hash       bytea UNIQUE,
    auth_state_expires_at timestamptz,
    -- Set when the person removes the connection. The row stays for its sync runs.
    deleted_at            timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, bank_application_id) REFERENCES bank_applications (user_id, id)
        ON DELETE SET NULL (bank_application_id)
);
CREATE INDEX bank_connections_application_idx ON bank_connections (user_id, bank_application_id);

CREATE TABLE accounts (
    id          uuid PRIMARY KEY,
    space_id    uuid NOT NULL REFERENCES spaces (id),
    managed_by  uuid NOT NULL,
    name        text NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('current', 'savings', 'card', 'loan', 'other')),
    currency    text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    iban        text,
    external_id text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, id),
    UNIQUE (managed_by, external_id),
    FOREIGN KEY (space_id, managed_by) REFERENCES space_members (space_id, user_id)
);
CREATE INDEX accounts_manager_idx ON accounts (space_id, managed_by);

CREATE TABLE account_links (
    id                 uuid PRIMARY KEY,
    user_id            uuid NOT NULL REFERENCES users (id),
    bank_connection_id uuid NOT NULL,
    account_id         uuid NOT NULL UNIQUE REFERENCES accounts (id) ON DELETE CASCADE,
    provider_uid       text NOT NULL,
    synced_until       date,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, bank_connection_id) REFERENCES bank_connections (user_id, id) ON DELETE CASCADE
);
CREATE INDEX account_links_connection_idx ON account_links (user_id, bank_connection_id);

CREATE TABLE account_shares (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL,
    account_id uuid NOT NULL,
    user_id    uuid NOT NULL,
    percent    numeric(5, 2) NOT NULL CHECK (percent BETWEEN 0 AND 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id, user_id),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (space_id, user_id) REFERENCES space_members (space_id, user_id)
);
CREATE INDEX account_shares_account_idx ON account_shares (space_id, account_id);
CREATE INDEX account_shares_member_idx ON account_shares (space_id, user_id);

CREATE TABLE balances (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL,
    account_id uuid NOT NULL,
    as_of      date NOT NULL,
    amount     numeric(19, 4) NOT NULL,
    currency   text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id, as_of),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX balances_account_idx ON balances (space_id, account_id);

CREATE TABLE transactions (
    id                     uuid PRIMARY KEY,
    space_id               uuid NOT NULL,
    account_id             uuid NOT NULL,
    source_key             text NOT NULL,
    booking_date           date NOT NULL,
    value_date             date,
    amount                 numeric(19, 4) NOT NULL,
    currency               text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    counterparty_name      text NOT NULL DEFAULT '',
    counterparty_iban      text NOT NULL DEFAULT '',
    purpose                text NOT NULL DEFAULT '',
    bank_code              text NOT NULL DEFAULT '',
    merchant_category_code text NOT NULL DEFAULT '',
    raw_payload            bytea NOT NULL,
    key_id                 text NOT NULL,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id, source_key),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX transactions_space_listing_idx ON transactions (space_id, booking_date DESC, id DESC);
CREATE INDEX transactions_account_listing_idx ON transactions (account_id, booking_date DESC, id DESC);
CREATE INDEX transactions_account_idx ON transactions (space_id, account_id);

CREATE TABLE sync_runs (
    id                 uuid PRIMARY KEY,
    user_id            uuid NOT NULL REFERENCES users (id),
    bank_connection_id uuid NOT NULL,
    state              text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'succeeded', 'failed')),
    lease_expires_at   timestamptz,
    error_code         text,
    inserted           integer NOT NULL DEFAULT 0 CHECK (inserted >= 0),
    started_at         timestamptz,
    finished_at        timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, bank_connection_id) REFERENCES bank_connections (user_id, id) ON DELETE CASCADE
);
CREATE INDEX sync_runs_connection_idx ON sync_runs (user_id, bank_connection_id, created_at DESC);
CREATE UNIQUE INDEX sync_runs_active_idx ON sync_runs (bank_connection_id) WHERE state IN ('queued', 'running');
CREATE INDEX sync_runs_queue_idx ON sync_runs (created_at) WHERE state IN ('queued', 'running');

-- The person of the transaction. NULLIF matters: after a transaction that set the value, a pooled
-- connection answers '' and not NULL, and ''::uuid fails. With NULL no row matches.
CREATE FUNCTION fintrack_current_user() RETURNS uuid
LANGUAGE sql STABLE
AS $$ SELECT NULLIF(current_setting('app.user_id', true), '')::uuid $$;

-- The spaces of that person. It reads space_members with the rights of the owner, so the policy of
-- space_members can use it.
CREATE FUNCTION fintrack_current_spaces() RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$ SELECT m.space_id FROM public.space_members m WHERE m.user_id = public.fintrack_current_user() $$;

-- The only ways into and out of a space. fintrack_app has no INSERT and no DELETE on spaces and
-- space_members, so nobody joins a space by its id and nobody removes another member.
-- +goose StatementBegin
CREATE FUNCTION fintrack_create_space(p_space_id uuid, p_member_id uuid, p_kind text, p_name text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    IF public.fintrack_current_user() IS NULL THEN
        RAISE EXCEPTION 'no current user';
    END IF;
    INSERT INTO public.spaces (id, kind, name) VALUES (p_space_id, p_kind, p_name);
    INSERT INTO public.space_members (id, space_id, kind, user_id)
    VALUES (p_member_id, p_space_id, p_kind, public.fintrack_current_user());
END
$$;
-- +goose StatementEnd

-- Removes the current person from a space, and the space with its invitations when nobody is left.
-- The foreign keys refuse it while the person still manages an account or holds a share there.
-- +goose StatementBegin
CREATE FUNCTION fintrack_leave_space(p_space_id uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM 1 FROM public.spaces WHERE id = p_space_id FOR UPDATE;
    DELETE FROM public.space_members WHERE space_id = p_space_id AND user_id = public.fintrack_current_user();
    IF FOUND AND NOT EXISTS (SELECT FROM public.space_members WHERE space_id = p_space_id) THEN
        DELETE FROM public.spaces WHERE id = p_space_id;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE FUNCTION fintrack_current_email() RETURNS text
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$ SELECT lower(u.email) FROM public.users u WHERE u.id = public.fintrack_current_user() $$;

CREATE FUNCTION fintrack_open_invitations()
RETURNS TABLE (id uuid, space_id uuid, space_name text, invited_by_name text, invited_by_email text, expires_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT i.id, i.space_id, s.name, u.name, u.email, i.expires_at
    FROM public.household_invitations i
    JOIN public.spaces s ON s.id = i.space_id
    JOIN public.users u ON u.id = i.invited_by
    WHERE i.email = public.fintrack_current_email() AND i.state = 'open' AND i.expires_at > now()
    ORDER BY i.created_at, i.id
    LIMIT 50
$$;

-- Returns the joined space, or NULL when there is no open invitation for the current person.
-- +goose StatementBegin
CREATE FUNCTION fintrack_accept_invitation(p_invitation_id uuid, p_member_id uuid) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
    joined uuid;
BEGIN
    -- The space is locked before the invitation, so the last member cannot leave in between.
    PERFORM 1 FROM public.spaces s
    JOIN public.household_invitations i ON i.space_id = s.id
    WHERE i.id = p_invitation_id
    FOR UPDATE OF s;
    UPDATE public.household_invitations SET state = 'accepted', updated_at = now()
    WHERE id = p_invitation_id AND state = 'open' AND expires_at > now()
      AND email = public.fintrack_current_email()
    RETURNING space_id INTO joined;
    IF joined IS NOT NULL THEN
        INSERT INTO public.space_members (id, space_id, kind, user_id)
        VALUES (p_member_id, joined, 'household', public.fintrack_current_user());
    END IF;
    RETURN joined;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION fintrack_decline_invitation(p_invitation_id uuid) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    UPDATE public.household_invitations SET state = 'declined', updated_at = now()
    WHERE id = p_invitation_id AND state = 'open' AND expires_at > now()
      AND email = public.fintrack_current_email();
    RETURN FOUND;
END
$$;
-- +goose StatementEnd

-- For the deletion of an account: the invitations to the own address and the ones the person sent.
CREATE FUNCTION fintrack_forget_invitations() RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    DELETE FROM public.household_invitations
    WHERE email = public.fintrack_current_email() OR invited_by = public.fintrack_current_user()
$$;

-- The worker knows no person before it has a run. It learns only the run and its person, and does
-- the rest under row-level security.
CREATE FUNCTION fintrack_claim_sync_run(p_lease_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.sync_runs r
    SET state = 'running', lease_expires_at = now() + make_interval(secs => p_lease_seconds),
        started_at = COALESCE(r.started_at, now()), updated_at = now()
    WHERE r.id = (
        SELECT q.id FROM public.sync_runs q
        WHERE q.state = 'queued' OR (q.state = 'running' AND q.lease_expires_at < now())
        ORDER BY q.created_at, q.id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    )
    RETURNING r.id, r.user_id
$$;

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['bank_applications', 'bank_connections', 'account_links', 'sync_runs'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY owner ON %I USING (user_id = fintrack_current_user()) WITH CHECK (user_id = fintrack_current_user())',
            t);
    END LOOP;
    FOREACH t IN ARRAY ARRAY['space_members', 'household_invitations', 'accounts', 'account_shares', 'balances', 'transactions'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY member ON %I USING (space_id IN (SELECT fintrack_current_spaces())) WITH CHECK (space_id IN (SELECT fintrack_current_spaces()))',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

ALTER TABLE spaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE spaces FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON spaces
    USING (id IN (SELECT fintrack_current_spaces())) WITH CHECK (id IN (SELECT fintrack_current_spaces()));

-- A later migration needs no grant: the default privileges cover the tables it adds.
GRANT USAGE ON SCHEMA public TO fintrack_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO fintrack_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO fintrack_app;
REVOKE INSERT, UPDATE, DELETE ON goose_db_version FROM fintrack_app;
REVOKE INSERT, UPDATE, DELETE ON spaces, space_members FROM fintrack_app;
GRANT UPDATE (name, updated_at) ON spaces TO fintrack_app;

-- +goose StatementBegin
DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY[
        'fintrack_current_user()', 'fintrack_current_spaces()', 'fintrack_create_space(uuid, uuid, text, text)',
        'fintrack_leave_space(uuid)', 'fintrack_current_email()', 'fintrack_open_invitations()',
        'fintrack_accept_invitation(uuid, uuid)', 'fintrack_decline_invitation(uuid)', 'fintrack_forget_invitations()',
        'fintrack_claim_sync_run(integer)'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
        EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO fintrack_app', f);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down

ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM fintrack_app;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM fintrack_app;
REVOKE USAGE ON SCHEMA public FROM fintrack_app;

DROP TABLE sync_runs, transactions, balances, account_shares, account_links, accounts, bank_connections,
    bank_applications, household_invitations, space_members, spaces, login_attempts, web_sessions, users;

DROP FUNCTION fintrack_claim_sync_run(integer);
DROP FUNCTION fintrack_forget_invitations();
DROP FUNCTION fintrack_decline_invitation(uuid);
DROP FUNCTION fintrack_accept_invitation(uuid, uuid);
DROP FUNCTION fintrack_open_invitations();
DROP FUNCTION fintrack_current_email();
DROP FUNCTION fintrack_leave_space(uuid);
DROP FUNCTION fintrack_create_space(uuid, uuid, text, text);
DROP FUNCTION fintrack_current_spaces();
DROP FUNCTION fintrack_current_user();

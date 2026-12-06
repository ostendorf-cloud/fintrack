-- migrate:up

-- A pending connection is created and has no consent yet. The status expiring
-- is computed when a connection is read and the read path never stores it.
ALTER TABLE provider_connections
    DROP CONSTRAINT provider_connections_status_check,
    ADD CONSTRAINT provider_connections_status_check CHECK (status IN ('pending', 'active', 'expiring', 'expired', 'error')),
    -- The session id of the provider, encrypted with the application key.
    -- Null for a kind without one.
    ADD COLUMN provider_session bytea,
    -- A SHA-256 hash of the state of a started authorisation. The state itself
    -- is never stored.
    ADD COLUMN auth_state_hash bytea,
    -- The state is valid until this time.
    ADD COLUMN auth_state_expires_at timestamptz,
    -- The bank the authorisation was started for.
    ADD COLUMN auth_bank_name text CONSTRAINT provider_connections_auth_bank_name_not_empty CHECK (auth_bank_name <> ''),
    ADD COLUMN auth_bank_country char(2) CONSTRAINT provider_connections_auth_bank_country_format CHECK (auth_bank_country ~ '^[A-Z]{2}$'),
    -- A started authorisation sets all four columns, no authorisation sets none.
    ADD CONSTRAINT provider_connections_auth_all_or_none CHECK (
        (auth_state_hash IS NULL) = (auth_state_expires_at IS NULL)
        AND (auth_state_hash IS NULL) = (auth_bank_name IS NULL)
        AND (auth_state_hash IS NULL) = (auth_bank_country IS NULL)
    );

-- migrate:down

DELETE FROM provider_connections WHERE status = 'pending';

ALTER TABLE provider_connections
    DROP CONSTRAINT provider_connections_auth_all_or_none,
    DROP COLUMN auth_bank_country,
    DROP COLUMN auth_bank_name,
    DROP COLUMN auth_state_expires_at,
    DROP COLUMN auth_state_hash,
    DROP COLUMN provider_session,
    DROP CONSTRAINT provider_connections_status_check,
    ADD CONSTRAINT provider_connections_status_check CHECK (status IN ('active', 'expiring', 'expired', 'error'));

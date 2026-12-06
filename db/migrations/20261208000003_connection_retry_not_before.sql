-- migrate:up

ALTER TABLE provider_connections
    -- The provider asked to wait until this time after a rate limited run.
    -- Null when it asked for nothing. A time in the past has no effect.
    ADD COLUMN retry_not_before timestamptz;

-- migrate:down

ALTER TABLE provider_connections
    DROP COLUMN retry_not_before;

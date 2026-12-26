-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- Set for a sync that the schedule queued. The schedule leaves one of the daily syncs to the person.
ALTER TABLE sync_runs ADD COLUMN scheduled boolean NOT NULL DEFAULT false;

-- What a bank has announced and not booked. Every sync replaces the rows of an account, so an id does
-- not last and nothing refers to one. They have a table of their own, so that no sum counts them.
CREATE TABLE pending_transactions (
    id                uuid PRIMARY KEY,
    space_id          uuid NOT NULL,
    account_id        uuid NOT NULL,
    entry_date        date NOT NULL,
    amount            numeric(19, 4) NOT NULL,
    currency          text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    counterparty_name text NOT NULL DEFAULT '',
    counterparty_iban text NOT NULL DEFAULT '',
    purpose           text NOT NULL DEFAULT '',
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX pending_transactions_account_idx ON pending_transactions (account_id, space_id);

ALTER TABLE pending_transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE pending_transactions FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON pending_transactions
    USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));

-- The schedule knows no person. It learns only which active connections had no sync for a while and
-- whose they are, and does the rest under row-level security.
CREATE FUNCTION cashflut_idle_connections(p_idle_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.user_id
    FROM public.bank_connections c
    LEFT JOIN LATERAL (
        SELECT r.state, r.created_at FROM public.sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 1
    ) latest ON true
    WHERE c.state = 'active' AND c.deleted_at IS NULL
      AND (latest.state IS NULL
           OR (latest.state IN ('succeeded', 'failed')
               AND latest.created_at <= now() - make_interval(secs => p_idle_seconds)))
    ORDER BY latest.created_at NULLS FIRST, c.id
    LIMIT 100
$$;
REVOKE ALL ON FUNCTION cashflut_idle_connections(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_idle_connections(integer) TO cashflut_app;

-- +goose Down

DROP FUNCTION cashflut_idle_connections(integer);
DROP TABLE pending_transactions;
ALTER TABLE sync_runs DROP COLUMN scheduled;

-- SPDX-License-Identifier: Elastic-2.0

-- name: ListBankApplications :many
SELECT id, provider, application_id, created_at FROM bank_applications WHERE user_id = @user_id ORDER BY id LIMIT 10;

-- name: GetBankApplication :one
SELECT id, application_id, private_key, key_id FROM bank_applications
WHERE user_id = @user_id AND provider = @provider;

-- name: InsertBankApplication :one
INSERT INTO bank_applications (id, user_id, provider, application_id, private_key, key_id)
VALUES (@id, @user_id, @provider, @application_id, @private_key, @key_id)
RETURNING id, provider, application_id, created_at;

-- name: DeleteBankApplication :execrows
DELETE FROM bank_applications WHERE id = @id AND user_id = @user_id;

-- name: CountLiveConnectionsOfApplication :one
SELECT count(*) FROM bank_connections
WHERE user_id = @user_id AND bank_application_id = @bank_application_id AND deleted_at IS NULL;

-- name: ListConnections :many
SELECT id, bank_application_id, bank_name, bank_country, state, session_id, key_id, consent_expires_at, last_synced_at
FROM bank_connections
WHERE user_id = sqlc.arg(user_id) AND deleted_at IS NULL
  AND (sqlc.narg('id')::uuid IS NULL OR id = sqlc.narg('id'))
ORDER BY bank_name, id
LIMIT 100;

-- name: LockConnection :one
SELECT id, bank_application_id, bank_name, bank_country, state, session_id, key_id, consent_expires_at, last_synced_at
FROM bank_connections
WHERE user_id = @user_id AND id = @id AND deleted_at IS NULL
FOR UPDATE;

-- name: CountConnections :one
SELECT count(*) FROM bank_connections WHERE user_id = @user_id AND deleted_at IS NULL;

-- name: InsertConnection :exec
INSERT INTO bank_connections (id, user_id, bank_application_id, bank_name, bank_country)
VALUES (@id, @user_id, @bank_application_id, @bank_name, @bank_country);

-- name: SetAuthState :exec
UPDATE bank_connections
SET auth_state_hash = @auth_state_hash, auth_state_expires_at = @auth_state_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: TakeAuthState :one
-- A state works once.
WITH found AS (
    SELECT c.id, c.auth_state_expires_at FROM bank_connections c
    WHERE c.user_id = @user_id AND c.auth_state_hash = @auth_state_hash AND c.deleted_at IS NULL
    FOR UPDATE
)
UPDATE bank_connections b SET auth_state_hash = NULL, auth_state_expires_at = NULL, updated_at = now()
FROM found
WHERE b.id = found.id
RETURNING b.id, found.auth_state_expires_at;

-- name: ActivateConnection :execrows
UPDATE bank_connections
SET state = 'active', session_id = @session_id, key_id = @key_id, consent_expires_at = @consent_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id AND deleted_at IS NULL;

-- name: SetConnectionState :exec
UPDATE bank_connections SET state = @state, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: SetConnectionSynced :exec
UPDATE bank_connections SET last_synced_at = @last_synced_at, failure_notified_at = NULL, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: RemoveConnection :exec
UPDATE bank_connections
SET state = 'revoked', session_id = NULL, key_id = NULL, auth_state_hash = NULL, auth_state_expires_at = NULL,
    deleted_at = now(), updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: DeleteLinksOfConnection :exec
DELETE FROM account_links WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id;

-- name: DeleteSyncRunsOfUser :exec
DELETE FROM sync_runs WHERE user_id = @user_id;

-- name: DeleteConnectionsOfUser :exec
DELETE FROM bank_connections WHERE user_id = @user_id;

-- name: DeleteBankApplicationsOfUser :exec
DELETE FROM bank_applications WHERE user_id = @user_id;

-- name: ListLinks :many
SELECT l.id, l.account_id, l.provider_uid, COALESCE(l.synced_until::text, '')::text AS synced_until,
       a.space_id, a.currency
FROM account_links l
JOIN accounts a ON a.id = l.account_id
WHERE l.user_id = @user_id AND l.bank_connection_id = @bank_connection_id
ORDER BY l.account_id
LIMIT 200;

-- name: LockAccountsOfConnection :many
-- Held while a connection loses accounts or its session. A batch of a running sync locks its account
-- first, so an open one has committed once this returns. By id, so that two holders cannot deadlock.
SELECT a.id FROM accounts a
JOIN account_links l ON l.account_id = a.id
WHERE l.user_id = @user_id AND l.bank_connection_id = @bank_connection_id
ORDER BY a.id
LIMIT 200
FOR UPDATE OF a;

-- name: FindOwnAccountByExternalID :one
SELECT id, space_id FROM accounts WHERE managed_by = @managed_by AND external_id = @external_id;

-- name: FindOwnAccountByIBAN :one
-- Only for an account that one of the two sides knows without a hash.
SELECT id, space_id FROM accounts
WHERE managed_by = sqlc.arg(managed_by) AND iban = sqlc.arg(iban) AND currency = sqlc.arg(currency)
  AND (external_id IS NULL OR sqlc.arg(has_external_id)::boolean = false)
ORDER BY id
LIMIT 1;

-- name: InsertAccount :exec
INSERT INTO accounts (id, space_id, managed_by, name, kind, currency, iban, external_id)
VALUES (@id, @space_id, @managed_by, @name, @kind, @currency, @iban, @external_id);

-- name: UpdateBankAccount :exec
UPDATE accounts
SET iban = COALESCE(sqlc.narg('iban'), iban), external_id = COALESCE(sqlc.narg('external_id'), external_id), updated_at = now()
WHERE id = sqlc.arg(id) AND managed_by = sqlc.arg(managed_by);

-- name: UpsertLink :exec
INSERT INTO account_links (id, user_id, bank_connection_id, account_id, provider_uid)
VALUES (@id, @user_id, @bank_connection_id, @account_id, @provider_uid)
ON CONFLICT (account_id) DO UPDATE
SET bank_connection_id = excluded.bank_connection_id, provider_uid = excluded.provider_uid, updated_at = now()
WHERE account_links.user_id = excluded.user_id;

-- name: SetSyncedUntil :exec
UPDATE account_links SET synced_until = CAST(CAST(@synced_until AS text) AS date), updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: UpsertBalance :exec
INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
VALUES (@id, @space_id, @account_id, CAST(CAST(@as_of AS text) AS date), CAST(CAST(@amount AS text) AS numeric), @currency)
ON CONFLICT (account_id, as_of) DO UPDATE
SET amount = excluded.amount, currency = excluded.currency, import_id = NULL, updated_at = now();

-- name: InsertTransaction :execrows
-- A key that exists stays as it is, also as the key that an imported row stands for.
INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, value_date, amount, currency,
    counterparty_name, counterparty_iban, purpose, bank_code, merchant_category_code, raw_payload, key_id)
SELECT sqlc.arg(id)::uuid, sqlc.arg(space_id)::uuid, sqlc.arg(account_id)::uuid, sqlc.arg(source_key)::text,
    CAST(CAST(sqlc.arg(booking_date) AS text) AS date), CAST(CAST(sqlc.narg('value_date') AS text) AS date),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency)::text, sqlc.arg(counterparty_name)::text,
    sqlc.arg(counterparty_iban)::text, sqlc.arg(purpose)::text, sqlc.arg(bank_code)::text,
    sqlc.arg(merchant_category_code)::text, sqlc.arg(raw_payload)::bytea, sqlc.arg(key_id)::text
WHERE NOT EXISTS (
    SELECT 1 FROM transactions t WHERE t.account_id = sqlc.arg(account_id) AND t.matched_key = sqlc.arg(source_key)::text
)
ON CONFLICT (account_id, source_key) DO NOTHING;

-- name: LockAccountSpace :one
-- Held while a batch of rows is written, so the account does not move to another space in between.
SELECT space_id FROM accounts WHERE id = @id FOR SHARE;

-- name: InsertSyncRun :execrows
INSERT INTO sync_runs (id, user_id, bank_connection_id, scheduled)
VALUES (@id, @user_id, @bank_connection_id, @scheduled)
ON CONFLICT (bank_connection_id) WHERE state IN ('queued', 'running') DO NOTHING;

-- name: ListRecentRuns :many
SELECT created_at, scheduled, state, error_code, finished_at FROM sync_runs
WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id
ORDER BY created_at DESC, id DESC
LIMIT @max_rows;

-- name: ListIdleConnections :many
-- Without a person: the active connections that had no sync for a while, and whose they are.
SELECT id::uuid AS id, user_id::uuid AS user_id FROM cashflut_idle_connections(@idle_seconds::integer);

-- name: ListLatestRuns :many
SELECT DISTINCT ON (bank_connection_id) bank_connection_id, state, error_code, inserted, finished_at
FROM sync_runs
WHERE user_id = @user_id
ORDER BY bank_connection_id, created_at DESC, id DESC
LIMIT 200;

-- name: ClaimSyncRun :one
SELECT id::uuid AS id, user_id::uuid AS user_id FROM cashflut_claim_sync_run(@lease_seconds::integer);

-- name: GetSyncRun :one
SELECT bank_connection_id FROM sync_runs WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: ExtendLease :execrows
UPDATE sync_runs SET lease_expires_at = @lease_expires_at, inserted = inserted + @inserted, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: EndRunningSyncRun :exec
-- The session the run reads with is replaced or removed, so it writes nothing more. A queued run
-- reads the connection again and stays.
UPDATE sync_runs
SET state = 'failed', error_code = @error_code, lease_expires_at = NULL, finished_at = now(), updated_at = now()
WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id AND state = 'running';

-- name: FinishSyncRun :execrows
-- Only a run that still runs has a result to store.
UPDATE sync_runs
SET state = @state, error_code = @error_code, lease_expires_at = NULL, finished_at = now(), updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: DeleteStaleLinks :exec
-- The accounts a renewed consent no longer names.
DELETE FROM account_links
WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id AND NOT (account_id = ANY(@account_ids::uuid[]));

-- name: DeletePendingOfAccount :exec
DELETE FROM pending_transactions WHERE account_id = @account_id;

-- name: InsertPendingTransaction :exec
INSERT INTO pending_transactions (id, space_id, account_id, entry_date, amount, currency,
    counterparty_name, counterparty_iban, purpose)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), CAST(CAST(sqlc.arg(entry_date) AS text) AS date),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency), sqlc.arg(counterparty_name),
    sqlc.arg(counterparty_iban), sqlc.arg(purpose));

-- name: DeletePendingOfConnection :exec
-- The pending rows of the accounts a connection reads, except the kept ones. kept_account_ids is an
-- empty list and never NULL, which would delete nothing.
DELETE FROM pending_transactions p
WHERE p.account_id IN (SELECT l.account_id FROM account_links l
                       WHERE l.user_id = @user_id AND l.bank_connection_id = @bank_connection_id)
  AND NOT (p.account_id = ANY(@kept_account_ids::uuid[]));

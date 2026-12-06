-- name: CreateConnection :one
INSERT INTO provider_connections (tenant_id, kind, name, status, consent_expires_at)
VALUES (NULLIF(current_setting('app.tenant_id', true), '')::uuid, sqlc.arg(kind), sqlc.arg(name), COALESCE(sqlc.narg(status)::text, 'active'), sqlc.narg(consent_expires_at))
RETURNING *;

-- name: ListConnections :many
SELECT * FROM provider_connections
ORDER BY created_at, id;

-- name: GetConnection :one
SELECT * FROM provider_connections
WHERE id = $1;

-- name: LockConnection :one
SELECT * FROM provider_connections
WHERE id = $1
FOR UPDATE;

-- name: UpdateConnectionSync :one
UPDATE provider_connections
SET status = sqlc.arg(status),
    consent_expires_at = sqlc.narg(consent_expires_at),
    last_synced_at = COALESCE(sqlc.narg(last_synced_at), last_synced_at)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetConnectionRetryNotBefore :one
UPDATE provider_connections
SET retry_not_before = sqlc.narg(retry_not_before)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetConnectionAuthorisation :one
UPDATE provider_connections
SET auth_state_hash = sqlc.arg(auth_state_hash),
    auth_state_expires_at = sqlc.arg(auth_state_expires_at),
    auth_bank_name = sqlc.arg(auth_bank_name),
    auth_bank_country = sqlc.arg(auth_bank_country)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ClearConnectionAuthorisation :one
UPDATE provider_connections
SET auth_state_hash = NULL,
    auth_state_expires_at = NULL,
    auth_bank_name = NULL,
    auth_bank_country = NULL
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: CompleteConnectionAuthorisation :one
UPDATE provider_connections
SET provider_session = sqlc.arg(provider_session),
    consent_expires_at = sqlc.arg(consent_expires_at),
    status = 'active',
    auth_state_hash = NULL,
    auth_state_expires_at = NULL,
    auth_bank_name = NULL,
    auth_bank_country = NULL
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteConnectionTransactions :exec
DELETE FROM transactions
WHERE account_id IN (SELECT a.id FROM accounts a WHERE a.connection_id = $1);

-- name: DeleteConnectionBalances :exec
DELETE FROM balances
WHERE account_id IN (SELECT a.id FROM accounts a WHERE a.connection_id = $1);

-- name: DeleteConnectionAccounts :exec
DELETE FROM accounts
WHERE connection_id = $1;

-- name: DeleteConnectionSyncRuns :exec
DELETE FROM sync_runs
WHERE connection_id = $1;

-- name: DeleteConnection :execrows
DELETE FROM provider_connections
WHERE id = $1;

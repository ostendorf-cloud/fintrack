-- name: CreateConnection :one
INSERT INTO provider_connections (tenant_id, kind, name, consent_expires_at)
VALUES (NULLIF(current_setting('app.tenant_id', true), '')::uuid, sqlc.arg(kind), sqlc.arg(name), sqlc.narg(consent_expires_at))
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

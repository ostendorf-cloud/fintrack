-- name: CreateAccount :one
INSERT INTO accounts (tenant_id, connection_id, external_id, name, currency, kind, share_percent)
VALUES (
    NULLIF(current_setting('app.tenant_id', true), '')::uuid,
    sqlc.arg(connection_id), sqlc.narg(external_id), sqlc.arg(name), sqlc.arg(currency), sqlc.arg(kind), sqlc.arg(share_percent)
)
RETURNING *;

-- name: ListAccounts :many
SELECT * FROM accounts
ORDER BY created_at, id;

-- name: ListConnectionAccounts :many
SELECT * FROM accounts
WHERE connection_id = $1
ORDER BY created_at, id;

-- name: GetAccount :one
SELECT * FROM accounts
WHERE id = $1;

-- name: FindAccountByExternalID :one
SELECT * FROM accounts
WHERE connection_id = sqlc.arg(connection_id) AND external_id = sqlc.arg(external_id);

-- name: UpdateAccount :one
UPDATE accounts
SET name = COALESCE(sqlc.narg(name), name),
    share_percent = COALESCE(sqlc.narg(share_percent), share_percent),
    archived = COALESCE(sqlc.narg(archived), archived)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetAccountCursor :exec
UPDATE accounts
SET sync_cursor = sqlc.arg(sync_cursor)
WHERE id = sqlc.arg(id);

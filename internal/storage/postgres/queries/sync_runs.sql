-- name: InsertSyncRun :one
INSERT INTO sync_runs (tenant_id, connection_id, started_at)
VALUES (NULLIF(current_setting('app.tenant_id', true), '')::uuid, sqlc.arg(connection_id), sqlc.arg(started_at))
RETURNING *;

-- name: ListSyncRunsSince :many
SELECT * FROM sync_runs
WHERE connection_id = sqlc.arg(connection_id) AND started_at > sqlc.arg(since)
ORDER BY started_at, id;

-- name: FinishSyncRun :exec
UPDATE sync_runs
SET status = sqlc.arg(status),
    error_code = sqlc.arg(error_code),
    finished_at = sqlc.arg(finished_at),
    inserted = sqlc.arg(inserted),
    updated = sqlc.arg(updated)
WHERE id = sqlc.arg(id);

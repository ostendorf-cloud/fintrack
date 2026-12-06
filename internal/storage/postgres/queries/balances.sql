-- name: InsertBalance :one
INSERT INTO balances (tenant_id, account_id, amount, currency, as_of, source)
VALUES (
    NULLIF(current_setting('app.tenant_id', true), '')::uuid,
    sqlc.arg(account_id), sqlc.arg(amount), sqlc.arg(currency), sqlc.arg(as_of), sqlc.arg(source)
)
RETURNING *;

-- name: UpsertProviderBalance :one
INSERT INTO balances (tenant_id, account_id, amount, currency, as_of, source)
VALUES (
    NULLIF(current_setting('app.tenant_id', true), '')::uuid,
    sqlc.arg(account_id), sqlc.arg(amount), sqlc.arg(currency), sqlc.arg(as_of), 'provider'
)
ON CONFLICT ON CONSTRAINT balances_day_key
DO UPDATE SET amount = EXCLUDED.amount, currency = EXCLUDED.currency
RETURNING *;

-- name: ListBalances :many
SELECT * FROM balances
WHERE account_id = sqlc.arg(account_id)
  AND (sqlc.narg(from_date)::date IS NULL OR as_of >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR as_of <= sqlc.narg(to_date))
ORDER BY as_of, created_at, id;

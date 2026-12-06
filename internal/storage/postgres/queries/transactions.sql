-- name: InsertTransaction :one
INSERT INTO transactions (
    tenant_id, account_id, source, external_id, status, amount, currency,
    creditor, debtor, remittance, bank_code, booking_date, value_date, raw_payload
)
VALUES (
    NULLIF(current_setting('app.tenant_id', true), '')::uuid,
    sqlc.arg(account_id), sqlc.arg(source), sqlc.narg(external_id), sqlc.arg(status), sqlc.arg(amount), sqlc.arg(currency),
    sqlc.arg(creditor), sqlc.arg(debtor), sqlc.arg(remittance), sqlc.arg(bank_code),
    sqlc.narg(booking_date), sqlc.narg(value_date), sqlc.narg(raw_payload)
)
RETURNING *;

-- name: FindTransactionByExternalID :one
SELECT * FROM transactions
WHERE account_id = sqlc.arg(account_id) AND external_id = sqlc.arg(external_id);

-- name: UpdateProviderTransaction :exec
UPDATE transactions
SET status = sqlc.arg(status),
    amount = sqlc.arg(amount),
    currency = sqlc.arg(currency),
    creditor = sqlc.arg(creditor),
    debtor = sqlc.arg(debtor),
    remittance = sqlc.arg(remittance),
    bank_code = sqlc.arg(bank_code),
    booking_date = sqlc.narg(booking_date),
    value_date = sqlc.narg(value_date),
    raw_payload = sqlc.narg(raw_payload)
WHERE id = sqlc.arg(id) AND source = 'provider';

-- name: GetTransaction :one
SELECT * FROM transactions
WHERE id = $1;

-- name: UpdateManualTransaction :one
UPDATE transactions
SET status = COALESCE(sqlc.narg(status), status),
    amount = COALESCE(sqlc.narg(amount), amount),
    currency = COALESCE(sqlc.narg(currency), currency),
    creditor = COALESCE(sqlc.narg(creditor), creditor),
    debtor = COALESCE(sqlc.narg(debtor), debtor),
    remittance = COALESCE(sqlc.narg(remittance), remittance),
    booking_date = COALESCE(sqlc.narg(booking_date), booking_date),
    value_date = COALESCE(sqlc.narg(value_date), value_date)
WHERE id = sqlc.arg(id) AND source = 'manual'
RETURNING *;

-- name: DeleteManualTransaction :execrows
DELETE FROM transactions
WHERE id = $1 AND source = 'manual';

-- name: ListTransactions :many
SELECT * FROM transactions
WHERE (sqlc.narg(account_id)::uuid IS NULL OR account_id = sqlc.narg(account_id))
  AND (sqlc.narg(category_id)::uuid IS NULL OR category_id = sqlc.narg(category_id))
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id))
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
       SELECT 1 FROM transaction_tags tt
       WHERE tt.transaction_id = transactions.id AND tt.tag_id = sqlc.narg(tag_id)))
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status))
  AND (sqlc.narg(from_date)::date IS NULL OR booking_date >= sqlc.narg(from_date))
  AND (sqlc.narg(to_date)::date IS NULL OR booking_date <= sqlc.narg(to_date))
  AND (sqlc.narg(min_amount)::numeric IS NULL OR amount >= sqlc.narg(min_amount))
  AND (sqlc.narg(max_amount)::numeric IS NULL OR amount <= sqlc.narg(max_amount))
  AND (sqlc.narg(tax_flag)::boolean IS NULL OR (tax_year IS NOT NULL) = sqlc.narg(tax_flag))
  AND (sqlc.narg(query)::text IS NULL
       OR creditor ILIKE '%' || sqlc.narg(query) || '%'
       OR debtor ILIKE '%' || sqlc.narg(query) || '%'
       OR remittance ILIKE '%' || sqlc.narg(query) || '%')
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (COALESCE(booking_date, DATE '0001-01-01'), id) < (sqlc.narg(after_date)::date, sqlc.narg(after_id)::uuid))
ORDER BY COALESCE(booking_date, DATE '0001-01-01') DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListTransactionTagIDs :many
SELECT transaction_id, tag_id FROM transaction_tags
WHERE transaction_id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY transaction_id, tag_id;

-- name: ListAccountAmounts :many
SELECT booking_date, amount FROM transactions
WHERE account_id = $1 AND booking_date IS NOT NULL;

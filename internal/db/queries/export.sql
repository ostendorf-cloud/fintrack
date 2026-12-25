-- SPDX-License-Identifier: Elastic-2.0

-- The reads of the export. Each filters on the manager, so that no row of an account that another
-- member manages leaves in a file.

-- name: ExportTransactions :many
SELECT t.id, t.account_id, a.name AS account_name, t.booking_date::text AS booking_date,
       COALESCE(t.value_date::text, '')::text AS value_date, t.amount::text AS amount, t.currency,
       t.counterparty_name, t.counterparty_iban, t.purpose, t.bank_code, t.merchant_category_code, t.source,
       COALESCE(c.key, '')::text AS category_key, COALESCE(c.name, '')::text AS category_name,
       COALESCE(t.category_source, '')::text AS category_source
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN categories c ON c.space_id = t.space_id AND c.id = t.category_id
WHERE a.managed_by = sqlc.arg(managed_by)
  AND (sqlc.narg('after_date')::text IS NULL
       OR (t.booking_date, t.id) > (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
ORDER BY t.booking_date, t.id
LIMIT sqlc.arg(max_rows);

-- name: ExportBalances :many
SELECT b.account_id, b.as_of::text AS as_of, b.amount::text AS amount
FROM balances b
JOIN accounts a ON a.id = b.account_id
WHERE a.managed_by = @managed_by
ORDER BY b.account_id, b.as_of;

-- name: ExportImports :many
SELECT i.id, i.account_id, i.format, i.inserted, COALESCE(i.first_date::text, '')::text AS first_date,
       COALESCE(i.last_date::text, '')::text AS last_date, i.created_at, i.undone_at
FROM imports i
JOIN accounts a ON a.id = i.account_id
WHERE a.managed_by = @managed_by
ORDER BY i.account_id, i.created_at, i.id;

-- name: ExportCsvMappings :many
SELECT m.account_id, m.mapping
FROM csv_mappings m
JOIN accounts a ON a.id = m.account_id
WHERE a.managed_by = @managed_by;

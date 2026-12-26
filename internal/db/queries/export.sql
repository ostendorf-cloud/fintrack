-- SPDX-License-Identifier: Elastic-2.0

-- The reads of the export. Each filters on the manager, so that no row of an account that another
-- member manages leaves in a file.

-- name: ExportTransactions :many
SELECT t.id, t.account_id, a.name AS account_name, t.booking_date::text AS booking_date,
       COALESCE(t.value_date::text, '')::text AS value_date, t.amount::text AS amount, t.currency,
       t.counterparty_name, t.counterparty_iban, t.purpose, t.bank_code, t.merchant_category_code, t.source,
       COALESCE(c.key, '')::text AS category_key, COALESCE(c.name, '')::text AS category_name,
       COALESCE(t.category_source, '')::text AS category_source,
       COALESCE(s.key, '')::text AS suggested_category_key, COALESCE(s.name, '')::text AS suggested_category_name,
       (CASE WHEN s.id IS NULL THEN '' ELSE t.suggestion_source END)::text AS suggestion_source
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN categories c ON c.space_id = t.space_id AND c.id = t.category_id
-- A suggestion shows only while nothing sorted the transaction.
LEFT JOIN categories s ON s.space_id = t.space_id AND s.id = t.suggested_category_id AND t.category_source IS NULL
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

-- name: ExportContracts :many
SELECT c.id, c.account_id, c.name, c.amount::text AS amount, c.currency, c.billing_interval, c.due_on::text AS due_on,
       c.notice_count, c.notice_unit, COALESCE(c.ends_on::text, '')::text AS ends_on, c.renewal_months, c.price_note,
       c.is_saving, c.counterparty_name, c.counterparty_iban
FROM contracts c
JOIN accounts a ON a.id = c.account_id
WHERE a.managed_by = @managed_by
ORDER BY c.account_id, c.id;

-- name: ExportContractRejections :many
SELECT r.id, r.account_id, r.counterparty_name, r.counterparty_iban, r.amount::text AS amount, r.currency,
       r.billing_interval, r.last_charge_on::text AS last_charge_on
FROM contract_rejections r
JOIN accounts a ON a.id = r.account_id
WHERE a.managed_by = @managed_by
ORDER BY r.account_id, r.id;

-- name: ExportBudgets :many
-- The budgets of the person and of their household, one row per limit.
SELECT b.id, b.space_id, s.kind AS space_kind, s.name AS space_name, COALESCE(c.key, '')::text AS category_key,
       COALESCE(c.name, '')::text AS category_name, b.period, b.currency,
       COALESCE(b.carry_over_since::text, '')::text AS carry_over_since,
       l.valid_from::text AS valid_from, l.amount::text AS amount
FROM budgets b
JOIN spaces s ON s.id = b.space_id
JOIN categories c ON c.id = b.category_id
JOIN budget_limits l ON l.budget_id = b.id
WHERE b.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
ORDER BY b.id, l.valid_from
LIMIT 100000;

-- name: ExportProjectTransactions :many
-- What the own projects and those of the household hold of the accounts that the person manages.
SELECT x.project_id, x.transaction_id
FROM project_transactions x
JOIN space_members pm ON pm.space_id = x.space_id AND pm.user_id = @user_id
JOIN transactions t ON t.id = x.transaction_id AND (pm.kind = 'personal' OR t.space_id = x.space_id)
JOIN accounts a ON a.id = t.account_id
WHERE a.managed_by = @user_id
ORDER BY x.project_id, t.booking_date, t.id
LIMIT 1000000;

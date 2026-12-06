-- The transaction columns of the API shape, with the tag ids as one array.

-- name: GetTransactionView :one
SELECT t.id, t.account_id, t.source, t.external_id, t.status, t.amount::text AS amount, t.currency,
       t.creditor, t.debtor, t.remittance, t.bank_code, t.booking_date, t.value_date,
       t.category_id, t.project_id, t.tax_year, t.tax_note, t.manual_fields,
       COALESCE((SELECT array_agg(tt.tag_id ORDER BY tt.tag_id)
                   FROM transaction_tags tt
                  WHERE tt.tenant_id = t.tenant_id AND tt.transaction_id = t.id), '{}')::uuid[] AS tag_ids
FROM transactions t
WHERE t.id = $1;

-- name: LockTransactionClassification :one
SELECT category_id, project_id, tax_year, tax_note, manual_fields
FROM transactions
WHERE id = $1
FOR UPDATE;

-- name: SetTransactionClassification :exec
UPDATE transactions
SET category_id = $2, project_id = $3, tax_year = $4, tax_note = $5, manual_fields = $6
WHERE id = $1;

-- A rule run leaves manual_fields alone. It also keeps every column whose field
-- is in manual_fields at the moment of the write. The update re-reads the row
-- after a concurrent patch commits, so a manual value is never overwritten.

-- name: ApplyRuleResult :exec
UPDATE transactions
SET category_id = CASE WHEN 'category_id' = ANY (manual_fields) THEN category_id ELSE sqlc.narg('category_id')::uuid END,
    project_id  = CASE WHEN 'project_id' = ANY (manual_fields) THEN project_id ELSE sqlc.narg('project_id')::uuid END,
    tax_year    = CASE WHEN 'tax_flag' = ANY (manual_fields) THEN tax_year ELSE sqlc.narg('tax_year')::integer END,
    tax_note    = CASE WHEN 'tax_flag' = ANY (manual_fields) THEN tax_note ELSE sqlc.arg('tax_note')::text END
WHERE id = sqlc.arg('id');

-- name: ClearTransactionTags :exec
DELETE FROM transaction_tags WHERE transaction_id = $1;

-- name: AddTransactionTags :exec
INSERT INTO transaction_tags (tenant_id, transaction_id, tag_id)
SELECT current_setting('app.tenant_id')::uuid, $1, unnest($2::uuid[])
ON CONFLICT DO NOTHING;

-- name: ListTaxTransactions :many
SELECT t.id, t.account_id, t.source, t.external_id, t.status, t.amount::text AS amount, t.currency,
       t.creditor, t.debtor, t.remittance, t.bank_code, t.booking_date, t.value_date,
       t.category_id, t.project_id, t.tax_year, t.tax_note, t.manual_fields,
       COALESCE((SELECT array_agg(tt.tag_id ORDER BY tt.tag_id)
                   FROM transaction_tags tt
                  WHERE tt.tenant_id = t.tenant_id AND tt.transaction_id = t.id), '{}')::uuid[] AS tag_ids
FROM transactions t
WHERE t.tax_year = $1
ORDER BY t.booking_date, t.id;

-- name: ListRuleInputs :many
SELECT id, amount::text AS amount, creditor, debtor, remittance,
       category_id, project_id, tax_year, tax_note, manual_fields
FROM transactions
ORDER BY id;

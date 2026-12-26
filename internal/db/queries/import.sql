-- SPDX-License-Identifier: Elastic-2.0

-- name: InsertImport :exec
INSERT INTO imports (id, space_id, account_id, format, inserted, first_date, last_date)
VALUES (@id, @space_id, @account_id, @format, @inserted,
    CAST(CAST(sqlc.arg(first_date) AS text) AS date), CAST(CAST(sqlc.arg(last_date) AS text) AS date));

-- name: InsertImportedTransactions :batchexec
INSERT INTO transactions (id, space_id, account_id, source, import_id, source_key, booking_date, value_date, amount, currency,
    counterparty_name, counterparty_iban, purpose, bank_code, merchant_category_code, raw_payload, key_id)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), 'import', sqlc.arg(import_id), sqlc.arg(source_key),
    CAST(CAST(sqlc.arg(booking_date) AS text) AS date), CAST(CAST(sqlc.narg('value_date') AS text) AS date),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency), sqlc.arg(counterparty_name), sqlc.arg(counterparty_iban),
    sqlc.arg(purpose), sqlc.arg(bank_code), sqlc.arg(merchant_category_code), sqlc.arg(raw_payload), sqlc.arg(key_id));

-- name: ListStoredKeys :many
SELECT id, source_key FROM transactions WHERE account_id = @account_id AND source_key = ANY(@keys::text[]);

-- name: ListComparableTransactions :many
-- The stored rows that a row of a file can resemble.
SELECT id, booking_date::text AS booking_date, amount::text AS amount, currency, counterparty_name, purpose, source
FROM transactions
WHERE account_id = sqlc.arg(account_id)
  AND booking_date BETWEEN CAST(CAST(sqlc.arg(from_date) AS text) AS date) AND CAST(CAST(sqlc.arg(to_date) AS text) AS date)
ORDER BY booking_date, id;

-- name: ListImports :many
SELECT id, format, inserted, COALESCE(first_date::text, '')::text AS first_date, COALESCE(last_date::text, '')::text AS last_date, created_at
FROM imports
WHERE account_id = @account_id AND undone_at IS NULL
ORDER BY created_at DESC, id DESC
LIMIT 1000;

-- name: GetCsvMapping :one
SELECT mapping FROM csv_mappings WHERE account_id = @account_id;

-- name: UpsertCsvMapping :exec
INSERT INTO csv_mappings (id, space_id, account_id, mapping)
VALUES (@id, @space_id, @account_id, @mapping)
ON CONFLICT (account_id) DO UPDATE SET mapping = excluded.mapping, updated_at = now();

-- name: InsertImportBalance :exec
-- A balance of the same day stays as it is.
INSERT INTO balances (id, space_id, account_id, import_id, as_of, amount, currency)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), sqlc.arg(import_id),
    CAST(CAST(sqlc.arg(as_of) AS text) AS date), CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency))
ON CONFLICT (account_id, as_of) DO NOTHING;

-- name: HasUnmatchedImports :one
SELECT EXISTS (SELECT 1 FROM transactions WHERE account_id = @account_id AND source = 'import' AND matched_key IS NULL);

-- name: IsKeyStored :one
SELECT EXISTS (
    SELECT 1 FROM transactions
    WHERE account_id = sqlc.arg(account_id) AND (source_key = sqlc.arg(key)::text OR matched_key = sqlc.arg(key)::text)
);

-- name: FindUnmatchedImport :one
-- The oldest imported row that no bank entry stands for yet, with the same day, amount and currency.
SELECT id FROM transactions
WHERE account_id = sqlc.arg(account_id) AND source = 'import' AND matched_key IS NULL
  AND booking_date = CAST(CAST(sqlc.arg(booking_date) AS text) AS date)
  AND amount = CAST(CAST(sqlc.arg(amount) AS text) AS numeric) AND currency = sqlc.arg(currency)
ORDER BY created_at, id
LIMIT 1;

-- name: MatchImport :exec
-- The row takes the texts of the bank, so that an undo of the import leaves a right bank row.
UPDATE transactions
SET matched_key = sqlc.arg(matched_key)::text, value_date = CAST(CAST(sqlc.narg('value_date') AS text) AS date),
    counterparty_name = sqlc.arg(counterparty_name), counterparty_iban = sqlc.arg(counterparty_iban), purpose = sqlc.arg(purpose),
    bank_code = sqlc.arg(bank_code), merchant_category_code = sqlc.arg(merchant_category_code),
    raw_payload = sqlc.arg(raw_payload), key_id = sqlc.arg(key_id),
    suggested_category_id = NULL, suggestion_source = NULL, updated_at = now()
WHERE account_id = sqlc.arg(account_id) AND id = sqlc.arg(id);

-- name: MarkImportUndone :execrows
UPDATE imports SET undone_at = now(), updated_at = now() WHERE account_id = @account_id AND id = @id AND undone_at IS NULL;

-- name: ReleaseMatchedTransactions :exec
-- The rows the bank has confirmed become rows of the bank.
UPDATE transactions
SET source = 'bank', source_key = matched_key, matched_key = NULL, import_id = NULL, updated_at = now()
WHERE account_id = @account_id AND import_id = @import_id::uuid AND matched_key IS NOT NULL;

-- name: DeleteImportedTransactions :exec
DELETE FROM transactions WHERE account_id = @account_id AND import_id = @import_id::uuid;

-- name: DeleteImportedBalances :exec
DELETE FROM balances WHERE account_id = @account_id AND import_id = @import_id::uuid;

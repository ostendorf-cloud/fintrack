-- SPDX-License-Identifier: Elastic-2.0

-- name: ListContracts :many
-- The contracts of the spaces of a person, each with the own share of its account. A personal
-- account counts in full. The order is the one the contracts are followed in.
SELECT c.id, c.space_id, c.account_id, s.kind AS space_kind, c.name, c.amount::text AS amount, c.currency,
       c.billing_interval, c.due_on::text AS due_on, c.notice_count, c.notice_unit,
       COALESCE(c.ends_on::text, '')::text AS ends_on, c.renewal_months, c.price_note, c.is_saving,
       c.counterparty_name, c.counterparty_iban,
       (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END)::numeric(5, 2)::text AS my_share_percent
FROM contracts c
JOIN spaces s ON s.id = c.space_id
LEFT JOIN account_shares sh ON sh.account_id = c.account_id AND sh.user_id = sqlc.arg(user_id)
WHERE c.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
ORDER BY c.id
LIMIT 2000;

-- name: ListContractRejections :many
SELECT r.id, r.space_id, r.account_id, r.counterparty_name, r.counterparty_iban, r.amount::text AS amount,
       r.currency, r.billing_interval, r.last_charge_on::text AS last_charge_on
FROM contract_rejections r
WHERE r.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
ORDER BY r.id
LIMIT 5000;

-- name: ListCharges :many
-- The booked outgoing payments from a day on that can be part of a contract: no transfer between
-- own accounts and no contribution. saving says that the category is one of saving.
SELECT t.id, t.account_id, t.space_id, t.booking_date::text AS booking_date, (-t.amount)::text AS amount,
       t.currency, t.counterparty_name, t.counterparty_iban, COALESCE(a.iban, '')::text AS account_iban,
       COALESCE(k.kind = 'saving', false)::boolean AS saving
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN categories k ON k.space_id = t.space_id AND k.id = t.category_id
WHERE t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND t.amount < 0
  AND t.booking_date >= CAST(CAST(sqlc.arg(from_date) AS text) AS date)
  AND COALESCE(k.kind, '') NOT IN ('transfer', 'contribution')
  AND (sqlc.narg('after_date')::text IS NULL
       OR (t.booking_date, t.id) > (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
ORDER BY t.booking_date, t.id
LIMIT sqlc.arg(max_rows);

-- name: CountContracts :one
SELECT count(*) FROM contracts WHERE space_id = @space_id;

-- name: InsertContract :exec
INSERT INTO contracts (id, space_id, account_id, name, amount, currency, billing_interval, due_on,
    notice_count, notice_unit, ends_on, renewal_months, price_note, is_saving, counterparty_name, counterparty_iban)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), sqlc.arg(name),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency), sqlc.arg(billing_interval),
    CAST(CAST(sqlc.arg(due_on) AS text) AS date), sqlc.narg(notice_count), sqlc.narg(notice_unit),
    CAST(CAST(sqlc.narg(ends_on) AS text) AS date), sqlc.narg(renewal_months), sqlc.arg(price_note),
    sqlc.arg(is_saving), sqlc.arg(counterparty_name), sqlc.arg(counterparty_iban));

-- name: UpdateContract :exec
UPDATE contracts
SET space_id = sqlc.arg(space_id), account_id = sqlc.arg(account_id), name = sqlc.arg(name),
    amount = CAST(CAST(sqlc.arg(amount) AS text) AS numeric), currency = sqlc.arg(currency),
    billing_interval = sqlc.arg(billing_interval), due_on = CAST(CAST(sqlc.arg(due_on) AS text) AS date),
    notice_count = sqlc.narg(notice_count), notice_unit = sqlc.narg(notice_unit),
    ends_on = CAST(CAST(sqlc.narg(ends_on) AS text) AS date), renewal_months = sqlc.narg(renewal_months),
    price_note = sqlc.arg(price_note), is_saving = sqlc.arg(is_saving),
    counterparty_name = sqlc.arg(counterparty_name), counterparty_iban = sqlc.arg(counterparty_iban), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: DeleteContract :exec
DELETE FROM contracts WHERE id = @id;

-- name: InsertContractRejection :exec
INSERT INTO contract_rejections (id, space_id, account_id, counterparty_name, counterparty_iban, amount,
    currency, billing_interval, last_charge_on)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), sqlc.arg(counterparty_name),
    sqlc.arg(counterparty_iban), CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency),
    sqlc.arg(billing_interval), CAST(CAST(sqlc.arg(last_charge_on) AS text) AS date));

-- name: DeleteContractRejection :exec
DELETE FROM contract_rejections WHERE id = @id;

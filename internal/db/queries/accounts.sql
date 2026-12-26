-- SPDX-License-Identifier: Elastic-2.0

-- name: ListAccounts :many
-- The accounts of the spaces of a person, each with its balance, the own share and the own part of
-- the balance. The balance is the latest stored one plus the imported and hand entered rows after
-- its day that no bank entry stands for: a bank balance already holds the rows of the bank.
-- A personal account counts in full. numeric rounds half away from zero.
-- ListBalanceCourse follows the same rule for the newest balance: keep both the same.
SELECT a.id, a.name, a.kind, a.currency, a.iban, a.managed_by, u.name AS manager_name, u.email AS manager_email,
       s.id AS space_id, s.kind AS space_kind, s.name AS space_name,
       COALESCE((b.amount + m.total)::text, '')::text AS balance, COALESCE(GREATEST(b.as_of, m.last)::text, '')::text AS balance_as_of,
       (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END)::numeric(5, 2)::text AS my_share_percent,
       COALESCE(round((b.amount + m.total) * (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END) / 100, 2)::text, '')::text AS my_balance
FROM accounts a
JOIN spaces s ON s.id = a.space_id
JOIN users u ON u.id = a.managed_by
LEFT JOIN account_shares sh ON sh.account_id = a.id AND sh.user_id = sqlc.arg(user_id)
LEFT JOIN LATERAL (
    SELECT amount, as_of FROM balances WHERE balances.account_id = a.id ORDER BY as_of DESC LIMIT 1
) b ON true
LEFT JOIN LATERAL (
    SELECT COALESCE(sum(t.amount), 0) AS total, max(t.booking_date) AS last FROM transactions t
    WHERE t.account_id = a.id AND t.booking_date > b.as_of AND t.currency = a.currency
      AND t.source <> 'bank' AND t.matched_key IS NULL
) m ON true
WHERE a.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('id')::uuid IS NULL OR a.id = sqlc.narg('id'))
ORDER BY s.kind DESC, a.name, a.id
LIMIT 500;

-- name: ListSharesOfSpaces :many
SELECT sh.account_id, sh.user_id, u.name, u.email, sh.percent::text AS percent
FROM account_shares sh
JOIN users u ON u.id = sh.user_id
WHERE sh.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
ORDER BY sh.account_id, u.name, sh.user_id
LIMIT 5000;

-- name: LockAccount :one
SELECT a.id, a.space_id, a.managed_by, a.external_id, a.iban, a.currency, s.kind AS space_kind
FROM accounts a
JOIN spaces s ON s.id = a.space_id
WHERE a.id = @id AND a.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
FOR UPDATE OF a;

-- name: RenameAccount :exec
UPDATE accounts SET name = @name, updated_at = now() WHERE id = @id;

-- name: MoveAccount :exec
-- The shares, balances and transactions follow through ON UPDATE CASCADE.
UPDATE accounts SET space_id = @space_id, updated_at = now() WHERE id = @id;

-- name: FindSameAccount :one
-- The same bank account in a space, connected by another person.
SELECT other.id FROM accounts other
JOIN accounts mine ON mine.id = sqlc.arg(id)
WHERE other.space_id = sqlc.arg(space_id) AND other.id <> mine.id
  AND (other.external_id = mine.external_id OR (other.iban = mine.iban AND other.currency = mine.currency))
LIMIT 1;

-- name: DeleteShares :exec
DELETE FROM account_shares WHERE account_id = @account_id;

-- name: DeleteSharesOfUser :exec
DELETE FROM account_shares WHERE space_id = @space_id AND user_id = @user_id;

-- name: InsertShare :exec
INSERT INTO account_shares (id, space_id, account_id, user_id, percent)
VALUES (@id, @space_id, @account_id, @user_id, CAST(CAST(@percent AS text) AS numeric));

-- name: ListManagedAccounts :many
SELECT id, space_id FROM accounts WHERE managed_by = @managed_by AND space_id = @space_id ORDER BY id;

-- name: IsAccountConnected :one
SELECT EXISTS (SELECT 1 FROM account_links WHERE account_id = @account_id AND user_id = @user_id);

-- name: DeleteAccount :exec
DELETE FROM accounts WHERE id = @id AND managed_by = @managed_by;

-- name: DeleteManagedAccounts :exec
DELETE FROM accounts WHERE managed_by = @managed_by;

-- name: ListAccountStates :many
-- Whether the own accounts are connected, and how the connection does.
SELECT l.account_id, c.id AS connection_id, c.state, c.last_synced_at
FROM account_links l
JOIN bank_connections c ON c.id = l.bank_connection_id
WHERE l.user_id = @user_id
LIMIT 500;

-- name: ListTransactions :many
SELECT t.id, t.account_id, a.name AS account_name, t.space_id, t.booking_date::text AS booking_date,
       COALESCE(t.value_date::text, '')::text AS value_date, t.amount::text AS amount, t.currency,
       t.counterparty_name, t.counterparty_iban, t.purpose, t.bank_code, t.merchant_category_code, t.source,
       t.category_id, COALESCE(t.category_source, '')::text AS category_source,
       t.suggested_category_id, COALESCE(t.suggestion_source, '')::text AS suggestion_source,
       -- The projects of the own spaces that hold it, the personal one first. One of the household
       -- holds it only while its account is in the household.
       ARRAY(
           SELECT x.project_id FROM project_transactions x
           JOIN space_members pm ON pm.space_id = x.space_id AND pm.user_id = sqlc.arg(user_id)
           WHERE x.transaction_id = t.id AND (pm.kind = 'personal' OR x.space_id = t.space_id)
           ORDER BY pm.kind DESC
       )::uuid[] AS project_ids
FROM transactions t
JOIN accounts a ON a.id = t.account_id
WHERE t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('id')::uuid IS NULL OR t.id = sqlc.narg('id'))
  AND (sqlc.narg('account_id')::uuid IS NULL OR t.account_id = sqlc.narg('account_id'))
  AND (sqlc.narg('space_id')::uuid IS NULL OR t.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('from_date')::text IS NULL OR t.booking_date >= CAST(CAST(sqlc.narg('from_date') AS text) AS date))
  AND (sqlc.narg('to_date')::text IS NULL OR t.booking_date <= CAST(CAST(sqlc.narg('to_date') AS text) AS date))
  AND (sqlc.narg('search')::text IS NULL
       OR t.counterparty_name ILIKE sqlc.narg('search') OR t.purpose ILIKE sqlc.narg('search'))
  AND (sqlc.narg('ids')::uuid[] IS NULL OR t.id = ANY(sqlc.narg('ids')::uuid[]))
  AND (sqlc.narg('category_id')::uuid IS NULL OR t.category_id IN (
       SELECT c.id FROM categories c WHERE c.id = sqlc.narg('category_id') OR c.parent_id = sqlc.narg('category_id')))
  AND (NOT sqlc.arg(unsorted)::boolean OR t.category_id IS NULL)
  AND (sqlc.narg('after_date')::text IS NULL
       OR (t.booking_date, t.id) < (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
ORDER BY t.booking_date DESC, t.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListPendingTransactions :many
SELECT p.id, p.account_id, a.name AS account_name, p.space_id, p.entry_date::text AS entry_date,
       p.amount::text AS amount, p.currency, p.counterparty_name, p.counterparty_iban, p.purpose
FROM pending_transactions p
JOIN accounts a ON a.id = p.account_id
WHERE p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('account_id')::uuid IS NULL OR p.account_id = sqlc.narg('account_id'))
  AND (sqlc.narg('space_id')::uuid IS NULL OR p.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('from_date')::text IS NULL OR p.entry_date >= CAST(CAST(sqlc.narg('from_date') AS text) AS date))
  AND (sqlc.narg('to_date')::text IS NULL OR p.entry_date <= CAST(CAST(sqlc.narg('to_date') AS text) AS date))
  AND (sqlc.narg('search')::text IS NULL
       OR p.counterparty_name ILIKE sqlc.narg('search') OR p.purpose ILIKE sqlc.narg('search'))
ORDER BY p.entry_date DESC, p.id DESC
LIMIT 500;

-- name: SetManualBalance :exec
-- The balance a person counted is stored for the day before theirs, or for the day of the latest
-- stored balance when that is later, without the rows after that day, so they still change it.
WITH day AS (
    SELECT GREATEST(CAST(CAST(sqlc.arg(date) AS text) AS date) - 1,
        (SELECT max(b.as_of) FROM balances b WHERE b.account_id = sqlc.arg(account_id))) AS as_of
)
INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
SELECT sqlc.arg(id)::uuid, sqlc.arg(space_id)::uuid, sqlc.arg(account_id)::uuid, day.as_of,
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric) - COALESCE((
        SELECT sum(t.amount) FROM transactions t
        WHERE t.account_id = sqlc.arg(account_id) AND t.booking_date > day.as_of
          AND t.currency = sqlc.arg(currency)::text AND t.source <> 'bank' AND t.matched_key IS NULL), 0),
    sqlc.arg(currency)::text
FROM day
ON CONFLICT (account_id, as_of) DO UPDATE
SET amount = excluded.amount, currency = excluded.currency, import_id = NULL, updated_at = now();

-- name: InsertManualTransaction :exec
INSERT INTO transactions (id, space_id, account_id, source, source_key, booking_date, amount, currency,
    counterparty_name, purpose, raw_payload, key_id)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), 'manual', sqlc.arg(source_key),
    CAST(CAST(sqlc.arg(booking_date) AS text) AS date), CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency),
    sqlc.arg(counterparty_name), sqlc.arg(purpose), sqlc.arg(raw_payload), sqlc.arg(key_id));

-- name: GetTransactionOrigin :one
SELECT source FROM transactions WHERE account_id = @account_id AND id = @id;

-- name: UpdateManualTransaction :exec
UPDATE transactions
SET booking_date = CAST(CAST(sqlc.arg(booking_date) AS text) AS date), amount = CAST(CAST(sqlc.arg(amount) AS text) AS numeric),
    counterparty_name = sqlc.arg(counterparty_name), purpose = sqlc.arg(purpose),
    -- The text changed, so a suggestion no longer fits and the model may be asked again.
    suggested_category_id = NULL, suggestion_source = NULL, updated_at = now()
WHERE account_id = sqlc.arg(account_id) AND id = sqlc.arg(id) AND source = 'manual';

-- name: DeleteManualTransaction :exec
DELETE FROM transactions WHERE account_id = @account_id AND id = @id AND source = 'manual';

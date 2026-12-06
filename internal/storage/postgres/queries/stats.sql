-- Booked transactions with the share of their account, for the statistics.
-- Amounts and shares leave as text, so no float and no driver number type
-- reaches the domain.

-- name: ListStatEntries :many
SELECT t.booking_date, t.amount::text AS amount, t.currency, t.creditor, t.category_id,
       a.share_percent::text AS share_percent
FROM transactions t
JOIN accounts a ON a.tenant_id = t.tenant_id AND a.id = t.account_id
WHERE t.status = 'booked'
  AND t.booking_date >= @from_date::date
  AND t.booking_date <= @to_date::date
ORDER BY t.booking_date, t.id;

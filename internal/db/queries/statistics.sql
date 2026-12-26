-- SPDX-License-Identifier: Elastic-2.0

-- name: ListMonthlySums :many
-- The chosen month and the 12 before it, per currency, from the month of the oldest transaction on.
WITH chosen AS (
    SELECT CAST(CAST(@month AS text) AS date) AS month
), counted AS (
    SELECT v.currency, date_trunc('month', v.booking_date)::date AS month, v.side, v.amount
    FROM counted_transactions v, chosen
    WHERE v.user_id = @user_id AND v.view = @view AND v.booking_date < chosen.month + interval '1 month'
), currencies AS (
    -- full_months is how many months the average of ListCategorySums covers: keep both the same.
    SELECT counted.currency, min(counted.month) AS first_month,
           LEAST(12, GREATEST(0, (extract(year FROM age(chosen.month, min(counted.month))) * 12
               + extract(month FROM age(chosen.month, min(counted.month))))::int - 1)) AS full_months
    FROM counted, chosen
    GROUP BY counted.currency, chosen.month HAVING max(counted.month) >= chosen.month - interval '12 months'
), sums AS (
    SELECT u.currency, u.full_months, m.month::date AS month,
           COALESCE(sum(c.amount) FILTER (WHERE c.side = 'income'), 0) AS income,
           COALESCE(-sum(c.amount) FILTER (WHERE c.side = 'spending'), 0) AS spending,
           COALESCE(-sum(c.amount) FILTER (WHERE c.side = 'saved'), 0) AS saved
    FROM chosen
    CROSS JOIN generate_series(chosen.month - interval '12 months', chosen.month, interval '1 month') AS m (month)
    JOIN currencies u ON u.first_month <= m.month
    LEFT JOIN counted c ON c.currency = u.currency AND c.month = m.month
    GROUP BY u.currency, u.full_months, m.month
)
SELECT currency, to_char(month, 'YYYY-MM')::text AS month, income::text AS income, spending::text AS spending,
       (income - spending)::text AS remaining, saved::text AS saved,
       COALESCE(CASE WHEN income > 0 THEN round((income - spending) * 100 / income, 1) END::text, '')::text AS savings_rate,
       full_months::int AS average_months
FROM sums
ORDER BY currency, month
LIMIT 1000;

-- name: ListCategorySums :many
-- The spending of the chosen month per category with the periods to compare. A main category has a
-- row with is_main and one per subcategory. Categories of two spaces with the same key are one.
WITH chosen AS (
    SELECT CAST(CAST(@month AS text) AS date) AS month
), counted AS (
    SELECT v.currency, date_trunc('month', v.booking_date)::date AS month, v.side, v.amount, v.main_id, v.sub_id,
           COALESCE(v.main_key, v.main_id::text, '') AS main, COALESCE(v.sub_key, v.sub_id::text) AS sub
    FROM counted_transactions v, chosen
    WHERE v.user_id = @user_id AND v.view = @view AND v.booking_date < chosen.month + interval '1 month'
), spans AS (
    -- The month of the oldest transaction is seldom complete, so the average starts after it.
    SELECT f.currency, f.first_month,
           LEAST(12, GREATEST(0, (extract(year FROM age(chosen.month, f.first_month)) * 12
               + extract(month FROM age(chosen.month, f.first_month)))::int - 1)) AS full_months
    FROM (SELECT currency, min(month) AS first_month FROM counted GROUP BY currency) f, chosen
), sums AS (
    SELECT c.currency, c.main, c.sub, GROUPING(c.sub) = 1 AS is_main,
           array_remove(array_agg(DISTINCT c.main_id), NULL) AS main_ids, array_remove(array_agg(DISTINCT c.sub_id), NULL) AS sub_ids,
           COALESCE(-sum(c.amount) FILTER (WHERE c.month = chosen.month), 0) AS spent,
           COALESCE(-sum(c.amount) FILTER (WHERE c.month = chosen.month - interval '1 month'), 0) AS previous,
           COALESCE(-sum(c.amount) FILTER (WHERE c.month = chosen.month - interval '12 months'), 0) AS last_year,
           COALESCE(-sum(c.amount) FILTER (WHERE c.month < chosen.month
               AND c.month >= chosen.month - make_interval(months => s.full_months)), 0) AS total
    FROM counted c JOIN spans s ON s.currency = c.currency CROSS JOIN chosen
    WHERE c.side = 'spending' AND c.month >= chosen.month - interval '12 months'
    GROUP BY c.currency, c.main, GROUPING SETS ((), (c.sub))
)
SELECT x.currency, x.is_main::boolean AS is_main, x.main::text AS main,
       (CASE WHEN x.is_main THEN x.main_ids ELSE x.sub_ids END)::uuid[] AS category_ids, x.spent::text AS spent,
       COALESCE(CASE WHEN chosen.month - interval '1 month' >= s.first_month THEN x.previous END::text, '')::text AS previous_month,
       COALESCE(CASE WHEN chosen.month - interval '12 months' >= s.first_month THEN x.last_year END::text, '')::text AS same_month_last_year,
       COALESCE(CASE WHEN s.full_months > 0 THEN round(x.total / s.full_months, 2) END::text, '')::text AS average
FROM sums x JOIN spans s ON s.currency = x.currency CROSS JOIN chosen
WHERE x.is_main OR x.sub IS NOT NULL
ORDER BY x.currency, x.spent DESC, x.main, x.is_main DESC, x.sub
LIMIT 5000;

-- name: ListCounterpartySums :many
-- The 10 counterparties with the most spending in the chosen month, per currency. The case of a name does not
-- count, and the newest spelling is shown.
WITH named AS (
    SELECT v.currency, lower(v.counterparty_name) AS key, -sum(v.amount) AS spent,
           (array_agg(v.counterparty_name ORDER BY v.booking_date DESC, v.transaction_id DESC))[1] AS name
    FROM counted_transactions v
    WHERE v.user_id = @user_id AND v.view = @view AND v.side = 'spending' AND v.counterparty_name <> ''
      AND v.booking_date >= CAST(CAST(@month AS text) AS date)
      AND v.booking_date < CAST(CAST(@month AS text) AS date) + interval '1 month'
    GROUP BY v.currency, lower(v.counterparty_name)
), ranked AS (
    SELECT *, row_number() OVER (PARTITION BY currency ORDER BY spent DESC, key) AS place FROM named WHERE spent > 0
)
SELECT currency, name::text AS name, spent::text AS spent FROM ranked
WHERE place <= 10
ORDER BY currency, place
LIMIT 500;

-- name: ListBalanceCourse :many
-- The balance at the end of the chosen month and of the 12 before it, today for the running month.
-- With a stored balance on that day or later, it is the next one minus the transactions in between.
-- After the last stored one it is what ListAccounts shows: keep both the same.
-- A depot has no course between its values: it keeps the last one until the next.
-- A row with an empty account_id is the total of a month. A row with one is that account in the chosen
-- month. balance is the sum with the stored signs. net is the one of the net worth, where a loan is
-- always a minus, and assets and debts are its parts above and below zero.
WITH chosen AS (
    SELECT CAST(CAST(@month AS text) AS date) AS month, CAST(CAST(@today AS text) AS date) AS today
), days AS (
    SELECT m.month::date AS month, LEAST((m.month + interval '1 month')::date - 1, chosen.today) AS day
    FROM chosen CROSS JOIN generate_series(chosen.month - interval '12 months', chosen.month, interval '1 month') AS m (month)
    WHERE m.month <= chosen.today
), own AS (
    SELECT a.id, a.currency, a.name, a.kind,
           CASE WHEN @view::text = 'household' OR s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END AS percent,
           (SELECT min(b.as_of) FROM balances b WHERE b.account_id = a.id) AS first_stored,
           (SELECT min(t.booking_date) FROM transactions t WHERE t.account_id = a.id) AS first_booked
    FROM accounts a
    JOIN spaces s ON s.id = a.space_id
    JOIN space_members m ON m.space_id = a.space_id AND m.user_id = @user_id
    LEFT JOIN account_shares sh ON sh.account_id = a.id AND sh.user_id = m.user_id
    WHERE @view::text = 'person' OR s.kind = 'household'
), points AS (
    SELECT o.currency, o.id, o.name, o.kind, d.month, o.percent, d.day < o.first_stored AS computed,
           CASE WHEN d.day < LEAST(o.first_stored, o.first_booked) THEN NULL
                WHEN n.as_of IS NOT NULL THEN n.amount - (
                    SELECT COALESCE(sum(t.amount), 0) FROM transactions t
                    WHERE t.account_id = o.id AND t.currency = o.currency AND t.booking_date > d.day AND t.booking_date <= n.as_of)
                ELSE l.amount + (
                    SELECT COALESCE(sum(t.amount), 0) FROM transactions t
                    WHERE t.account_id = o.id AND t.currency = o.currency AND t.booking_date > l.as_of AND t.booking_date <= d.day
                      AND t.source <> 'bank' AND t.matched_key IS NULL)
           END AS balance
    FROM own o CROSS JOIN days d
    LEFT JOIN LATERAL (
        SELECT b.as_of, b.amount FROM balances b WHERE b.account_id = o.id AND b.as_of >= d.day AND (o.kind <> 'depot' OR b.as_of = d.day)
        ORDER BY b.as_of LIMIT 1
    ) n ON true
    LEFT JOIN LATERAL (
        SELECT b.as_of, b.amount FROM balances b WHERE b.account_id = o.id AND b.as_of < d.day ORDER BY b.as_of DESC LIMIT 1
    ) l ON true
    WHERE o.percent > 0
), parts AS (
    SELECT currency, month, id, name, kind, computed,
           CASE WHEN percent = 100 THEN balance ELSE round(balance * percent / 100, 2) END AS part
    FROM points
), counted AS (
    SELECT currency, month, id, name, kind, computed, part,
           CASE WHEN kind = 'loan' THEN -abs(part) ELSE part END AS net
    FROM parts
)
SELECT currency, to_char(month, 'YYYY-MM')::text AS month, COALESCE(id::text, '')::text AS account_id,
       COALESCE(name, '')::text AS account_name, COALESCE(kind, '')::text AS account_kind,
       COALESCE(sum(part)::text, '')::text AS balance, COALESCE(sum(net)::text, '')::text AS net,
       COALESCE(sum(net) FILTER (WHERE net > 0), 0)::text AS assets,
       COALESCE(sum(net) FILTER (WHERE net < 0), 0)::text AS debts,
       COALESCE(bool_or(computed) FILTER (WHERE part IS NOT NULL), false)::boolean AS computed,
       (count(*) FILTER (WHERE part IS NULL))::int AS accounts_missing
FROM counted
GROUP BY GROUPING SETS ((currency, month), (currency, month, id, name, kind))
HAVING GROUPING(id) = 1 OR month = CAST(CAST(@month AS text) AS date)
ORDER BY currency, month, GROUPING(id) DESC, name, id
LIMIT 5000;

-- name: ListCountedTransactions :many
-- The transactions behind a figure, newest first, each with what it counts.
SELECT v.transaction_id, v.amount::text AS counted_amount, v.booking_date::text AS booking_date
FROM counted_transactions v
WHERE v.user_id = @user_id AND v.view = @view AND v.currency = @currency AND v.side = ANY(@sides::text[])
  AND v.booking_date >= CAST(CAST(@from_month AS text) AS date)
  AND v.booking_date < CAST(CAST(@to_month AS text) AS date) + interval '1 month'
  AND (sqlc.narg('category_ids')::uuid[] IS NULL
       OR v.main_id = ANY(sqlc.narg('category_ids')::uuid[]) OR v.sub_id = ANY(sqlc.narg('category_ids')::uuid[]))
  AND (NOT @unsorted::boolean OR v.main_id IS NULL)
  AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('counterparty')::text IS NULL OR lower(v.counterparty_name) = lower(btrim(sqlc.narg('counterparty')::text)))
  AND (sqlc.narg('after_date')::text IS NULL
       OR (v.booking_date, v.transaction_id) < (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
ORDER BY v.booking_date DESC, v.transaction_id DESC
LIMIT @max_rows;

-- name: ListPeriodCategorySums :many
-- The sums of whole months per category and side, with those of a second period to compare. A main
-- category has a row with is_main and one per subcategory, as in ListCategorySums.
WITH bounds AS (
    SELECT CAST(CAST(@from_month AS text) AS date) AS a, (CAST(CAST(@to_month AS text) AS date) + interval '1 month')::date AS b,
           CAST(CAST(sqlc.narg('compare_from') AS text) AS date) AS c,
           (CAST(CAST(sqlc.narg('compare_to') AS text) AS date) + interval '1 month')::date AS d
), counted AS (
    SELECT v.currency, v.side, COALESCE(v.main_key, v.main_id::text, '') AS main, COALESCE(v.sub_key, v.sub_id::text) AS sub,
           v.main_id, v.sub_id, v.space_id, CASE WHEN v.side = 'income' THEN v.amount ELSE -v.amount END AS amount,
           v.booking_date >= bounds.a AND v.booking_date < bounds.b AS chosen,
           COALESCE(v.booking_date >= bounds.c AND v.booking_date < bounds.d, false) AS compared
    FROM counted_transactions v CROSS JOIN bounds
    WHERE v.user_id = @user_id AND v.view = @view
      AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
      AND (sqlc.narg('category_ids')::uuid[] IS NULL
           OR v.main_id = ANY(sqlc.narg('category_ids')::uuid[]) OR v.sub_id = ANY(sqlc.narg('category_ids')::uuid[]))
      AND v.booking_date >= LEAST(bounds.a, bounds.c) AND v.booking_date < GREATEST(bounds.b, bounds.d)
), sums AS (
    SELECT currency, side, main, sub, GROUPING(sub) = 1 AS is_main,
           array_remove(array_agg(DISTINCT main_id), NULL) AS main_ids, array_remove(array_agg(DISTINCT sub_id), NULL) AS sub_ids,
           array_agg(DISTINCT space_id) AS space_ids,
           COALESCE(sum(amount) FILTER (WHERE chosen), 0) AS amount, COALESCE(sum(amount) FILTER (WHERE compared), 0) AS compared
    FROM counted WHERE chosen OR compared
    GROUP BY currency, side, main, GROUPING SETS ((), (sub))
)
SELECT currency, side::text AS side, is_main::boolean AS is_main, main::text AS main,
       (CASE WHEN is_main THEN main_ids ELSE sub_ids END)::uuid[] AS category_ids, space_ids::uuid[] AS space_ids,
       amount::text AS amount, compared::text AS compared, (amount - compared)::text AS difference,
       COALESCE(round((amount - compared) * 100 / NULLIF(abs(compared), 0), 1)::text, '')::text AS change_percent
FROM sums WHERE is_main OR sub IS NOT NULL
ORDER BY currency, side, amount DESC, main, is_main DESC, sub
LIMIT 5000;

-- name: ListPeriodTotals :many
-- The figures of the same periods and filters per currency. The database does every sum and
-- difference.
WITH bounds AS (
    SELECT CAST(CAST(@from_month AS text) AS date) AS a, (CAST(CAST(@to_month AS text) AS date) + interval '1 month')::date AS b,
           CAST(CAST(sqlc.narg('compare_from') AS text) AS date) AS c,
           (CAST(CAST(sqlc.narg('compare_to') AS text) AS date) + interval '1 month')::date AS d
), counted AS (
    SELECT v.currency, v.side, v.amount, v.space_id,
           v.booking_date >= bounds.a AND v.booking_date < bounds.b AS chosen,
           COALESCE(v.booking_date >= bounds.c AND v.booking_date < bounds.d, false) AS compared
    FROM counted_transactions v CROSS JOIN bounds
    WHERE v.user_id = @user_id AND v.view = @view
      AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
      AND (sqlc.narg('category_ids')::uuid[] IS NULL
           OR v.main_id = ANY(sqlc.narg('category_ids')::uuid[]) OR v.sub_id = ANY(sqlc.narg('category_ids')::uuid[]))
      AND v.booking_date >= LEAST(bounds.a, bounds.c) AND v.booking_date < GREATEST(bounds.b, bounds.d)
), sums AS (
    SELECT currency, array_agg(DISTINCT space_id) AS space_ids,
           COALESCE(sum(amount) FILTER (WHERE chosen AND side = 'income'), 0) AS income,
           COALESCE(-sum(amount) FILTER (WHERE chosen AND side = 'spending'), 0) AS spending,
           COALESCE(-sum(amount) FILTER (WHERE chosen AND side = 'saved'), 0) AS saved,
           COALESCE(sum(amount) FILTER (WHERE compared AND side = 'income'), 0) AS income_compared,
           COALESCE(-sum(amount) FILTER (WHERE compared AND side = 'spending'), 0) AS spending_compared,
           COALESCE(-sum(amount) FILTER (WHERE compared AND side = 'saved'), 0) AS saved_compared
    FROM counted WHERE chosen OR compared
    GROUP BY currency
), figures AS (
    SELECT currency, space_ids, 'income'::text AS figure, 1 AS place, (income)::numeric AS amount, (income_compared)::numeric AS compared FROM sums
    UNION ALL
    SELECT currency, space_ids, 'spending'::text AS figure, 2 AS place, (spending)::numeric AS amount, (spending_compared)::numeric AS compared FROM sums
    UNION ALL
    SELECT currency, space_ids, 'remaining'::text AS figure, 3 AS place, (income - spending)::numeric AS amount, (income_compared - spending_compared)::numeric AS compared FROM sums
    UNION ALL
    SELECT currency, space_ids, 'saved'::text AS figure, 4 AS place, (saved)::numeric AS amount, (saved_compared)::numeric AS compared FROM sums
)
SELECT currency, figure::text AS figure, space_ids::uuid[] AS space_ids,
       amount::text AS amount, compared::text AS compared, (amount - compared)::text AS difference,
       COALESCE(round((amount - compared) * 100 / NULLIF(abs(compared), 0), 1)::text, '')::text AS change_percent
FROM figures
ORDER BY currency, place
LIMIT 500;

-- name: SumFoundTransactions :many
-- What all payments that a search matches add up to in the view of the person, with their shares
-- and without transfers. The matching IDs are read once: a join back to transactions would make the
-- planner read them for each row.
SELECT v.currency, count(*)::bigint AS payments,
       COALESCE(-sum(v.amount) FILTER (WHERE v.side = 'spending'), 0)::text AS spent,
       COALESCE(sum(v.amount) FILTER (WHERE v.side = 'income'), 0)::text AS received,
       COALESCE(-sum(v.amount) FILTER (WHERE v.side = 'saved'), 0)::text AS saved,
       array_agg(DISTINCT v.space_id)::uuid[] AS space_ids
FROM counted_transactions v
WHERE v.user_id = @user_id AND v.view = 'person'
  AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('from_date')::text IS NULL OR v.booking_date >= CAST(CAST(sqlc.narg('from_date') AS text) AS date))
  AND (sqlc.narg('to_date')::text IS NULL OR v.booking_date <= CAST(CAST(sqlc.narg('to_date') AS text) AS date))
  AND v.transaction_id = ANY(ARRAY(
      SELECT t.id FROM transactions t
      WHERE t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
        AND (t.counterparty_name ILIKE @search::text OR t.purpose ILIKE @search::text)))
GROUP BY v.currency
ORDER BY v.currency
LIMIT 200;

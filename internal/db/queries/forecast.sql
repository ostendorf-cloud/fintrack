-- SPDX-License-Identifier: Elastic-2.0

-- name: ListUsualFlows :many
-- What usually changes the balance of the given accounts per month, without the payments of
-- contracts: the average of up to 12 full months before the running one, per currency. net holds
-- every booking, so it also has the transfers and contributions that counted_transactions leaves
-- out. moved is that part. rest is the part of net after this day of the month. variance is the one
-- of net between the months.
WITH chosen AS (
    SELECT d.today, date_trunc('month', d.today)::date AS month,
           extract(day FROM d.today) = extract(day FROM date_trunc('month', d.today) + interval '1 month - 1 day') AS last_day
    FROM (SELECT CAST(CAST(@today AS text) AS date) AS today) d
), own AS (
    SELECT a.id, a.currency,
           CASE WHEN @view::text = 'household' OR s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END AS percent
    FROM accounts a
    JOIN spaces s ON s.id = a.space_id
    LEFT JOIN account_shares sh ON sh.account_id = a.id AND sh.user_id = @user_id
    WHERE a.id = ANY(@account_ids::uuid[])
), spans AS (
    -- The month of the oldest booking is seldom complete, so the average starts after it.
    SELECT f.currency, LEAST(12, GREATEST(0, (extract(year FROM age(chosen.month, f.first)) * 12
               + extract(month FROM age(chosen.month, f.first)))::int - 1)) AS full_months
    FROM (SELECT o.currency, date_trunc('month', min(t.booking_date))::date AS first
          FROM own o JOIN transactions t ON t.account_id = o.id AND t.currency = o.currency
          GROUP BY o.currency) f CROSS JOIN chosen
), booked AS (
    SELECT o.currency, date_trunc('month', t.booking_date)::date AS month,
           sum(CASE WHEN o.percent = 100 THEN t.amount ELSE round(t.amount * o.percent / 100, 2) END) AS net,
           sum(CASE WHEN o.percent = 100 THEN t.amount ELSE round(t.amount * o.percent / 100, 2) END)
               FILTER (WHERE NOT chosen.last_day AND extract(day FROM t.booking_date) > extract(day FROM chosen.today)) AS rest
    FROM own o CROSS JOIN chosen
    JOIN transactions t ON t.account_id = o.id AND t.currency = o.currency
        AND t.booking_date >= chosen.month - interval '12 months' AND t.booking_date < chosen.month
    WHERE t.id <> ALL(@paid_ids::uuid[])
    GROUP BY o.currency, date_trunc('month', t.booking_date)::date
), months AS (
    -- Also the months without a booking.
    SELECT p.currency, p.full_months, COALESCE(b.net, 0) AS net, COALESCE(b.rest, 0) AS rest
    FROM spans p CROSS JOIN chosen
    CROSS JOIN LATERAL generate_series(chosen.month - make_interval(months => p.full_months), chosen.month - interval '1 month', interval '1 month') AS g (month)
    LEFT JOIN booked b ON b.currency = p.currency AND b.month = g.month::date
), counted AS (
    SELECT p.currency,
           COALESCE(sum(v.amount) FILTER (WHERE v.side = 'income'), 0) / p.full_months AS income,
           COALESCE(-sum(v.amount) FILTER (WHERE v.side = 'spending'), 0) / p.full_months AS spending,
           COALESCE(-sum(v.amount) FILTER (WHERE v.side = 'saved'), 0) / p.full_months AS saved
    FROM spans p CROSS JOIN chosen
    JOIN own o ON o.currency = p.currency
    JOIN counted_transactions v ON v.account_id = o.id AND v.currency = o.currency
        AND v.booking_date >= chosen.month - make_interval(months => p.full_months) AND v.booking_date < chosen.month
    WHERE p.full_months > 0 AND v.user_id = @user_id AND v.view = @view AND v.transaction_id <> ALL(@paid_ids::uuid[])
    GROUP BY p.currency, p.full_months
), sums AS (
    SELECT currency, full_months, avg(net) AS net, avg(rest) AS rest, COALESCE(var_samp(net), 0) AS variance
    FROM months GROUP BY currency, full_months
)
SELECT s.currency, s.full_months::int AS full_months, s.net::text AS net, s.rest::text AS rest, s.variance::text AS variance,
       COALESCE(c.income, 0)::text AS income, COALESCE(c.spending, 0)::text AS spending, COALESCE(c.saved, 0)::text AS saved,
       (s.net - COALESCE(c.income - c.spending - c.saved, 0))::text AS moved
FROM sums s LEFT JOIN counted c ON c.currency = s.currency
ORDER BY s.currency
LIMIT 500;

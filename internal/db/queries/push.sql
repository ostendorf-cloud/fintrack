-- SPDX-License-Identifier: Elastic-2.0

-- name: UpsertPushSubscription :one
INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale)
VALUES (@id, @user_id, @endpoint, @p256dh, @auth, @locale)
ON CONFLICT (user_id, endpoint) DO UPDATE
SET p256dh = excluded.p256dh, auth = excluded.auth, locale = excluded.locale, updated_at = now()
RETURNING id;

-- name: DeleteOldPushSubscriptions :exec
-- Keeps the newest devices of a person.
DELETE FROM push_subscriptions p
WHERE p.user_id = @user_id AND p.id NOT IN (
    SELECT s.id FROM push_subscriptions s WHERE s.user_id = @user_id
    ORDER BY s.updated_at DESC, s.id DESC LIMIT @kept
);

-- name: ListPushSubscriptions :many
SELECT id, endpoint, p256dh, auth, locale FROM push_subscriptions WHERE user_id = @user_id ORDER BY id LIMIT 100;

-- name: DeletePushSubscription :execrows
DELETE FROM push_subscriptions WHERE user_id = @user_id AND id = @id;

-- name: DeletePushSubscriptionsOfUser :exec
DELETE FROM push_subscriptions WHERE user_id = @user_id;

-- name: ListPeopleWithDevices :many
-- Without a person: who has a device that takes notifications.
SELECT id::uuid AS id FROM fintrack_people_with_devices() AS id;

-- name: ClaimConsentNotices :many
UPDATE bank_connections SET consent_notified_for = consent_expires_at, updated_at = now()
WHERE user_id = @user_id AND deleted_at IS NULL AND state = 'active'
  AND consent_expires_at > @now AND consent_expires_at <= @warn_until
  AND consent_notified_for IS DISTINCT FROM consent_expires_at
RETURNING id;

-- name: ReleaseConsentNotices :exec
UPDATE bank_connections SET consent_notified_for = NULL, updated_at = now()
WHERE user_id = @user_id AND id = ANY(@ids::uuid[]);

-- name: ClaimFailureNotices :many
-- A run that a renewal replaced says nothing about the bank.
UPDATE bank_connections c SET failure_notified_at = sqlc.arg(now), updated_at = now()
WHERE c.user_id = sqlc.arg(user_id) AND c.deleted_at IS NULL AND c.state = 'active' AND c.failure_notified_at IS NULL
  AND COALESCE(c.last_synced_at, c.created_at) <= sqlc.arg(no_success_since)::timestamptz
  AND 3 = (
    SELECT count(*) FROM (
        SELECT r.state FROM sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id AND r.state IN ('succeeded', 'failed')
          AND r.error_code IS DISTINCT FROM 'consent_renewed'
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 3
    ) latest
    WHERE latest.state = 'failed'
  )
RETURNING c.id;

-- name: ReleaseFailureNotices :exec
UPDATE bank_connections SET failure_notified_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = ANY(@ids::uuid[]);

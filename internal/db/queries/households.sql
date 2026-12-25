-- SPDX-License-Identifier: Elastic-2.0

-- name: CreateSpace :exec
SELECT cashflut_create_space(@space_id::uuid, @member_id::uuid, @kind::text, @name::text);

-- name: LeaveSpace :exec
SELECT cashflut_leave_space(@space_id::uuid);

-- name: GetSpaceOfUser :one
SELECT s.id, s.name, s.kind FROM spaces s
JOIN space_members m ON m.space_id = s.id
WHERE m.user_id = @user_id AND m.kind = @kind;

-- name: LockSpace :one
SELECT id, name, kind FROM spaces WHERE id = @id FOR UPDATE;

-- name: GetHousehold :one
SELECT s.id, s.name FROM spaces s
JOIN space_members m ON m.space_id = s.id
WHERE s.id = @id AND s.kind = 'household' AND m.user_id = @user_id;

-- name: RenameSpace :exec
UPDATE spaces SET name = @name, updated_at = now() WHERE id = @id;

-- name: ListMembers :many
SELECT u.id AS user_id, u.name, u.email FROM space_members m
JOIN users u ON u.id = m.user_id
WHERE m.space_id = @space_id
ORDER BY m.created_at, m.id
LIMIT 100;

-- name: InsertInvitation :exec
-- An open invitation to the same address gets a new end.
INSERT INTO household_invitations (id, space_id, email, invited_by, expires_at)
VALUES (@id, @space_id, @email, @invited_by, @expires_at)
ON CONFLICT (space_id, email) WHERE state = 'open'
DO UPDATE SET expires_at = excluded.expires_at, invited_by = excluded.invited_by, updated_at = now();

-- name: GetOpenInvitationByEmail :one
SELECT id, email, state, expires_at, created_at FROM household_invitations
WHERE space_id = @space_id AND email = @email AND state = 'open';

-- name: ListInvitations :many
SELECT i.id, i.email, i.state, i.expires_at, i.created_at, u.name AS invited_by_name
FROM household_invitations i
JOIN users u ON u.id = i.invited_by
WHERE i.space_id = @space_id
ORDER BY i.created_at DESC, i.id
LIMIT 100;

-- name: CountOpenInvitations :one
SELECT count(*) FROM household_invitations WHERE space_id = @space_id AND state = 'open' AND expires_at > now();

-- name: WithdrawInvitation :execrows
UPDATE household_invitations SET state = 'withdrawn', updated_at = now()
WHERE id = @id AND space_id = @space_id AND state = 'open';

-- name: ListReceivedInvitations :many
SELECT id::uuid AS id, space_id::uuid AS space_id, space_name::text AS space_name,
       invited_by_name::text AS invited_by_name, invited_by_email::text AS invited_by_email,
       expires_at::timestamptz AS expires_at
FROM cashflut_open_invitations();

-- name: AcceptInvitation :one
SELECT cashflut_accept_invitation(@invitation_id::uuid, @member_id::uuid) AS space_id;

-- name: DeclineInvitation :one
SELECT cashflut_decline_invitation(@invitation_id::uuid) AS declined;

-- name: ForgetInvitations :exec
SELECT cashflut_forget_invitations();

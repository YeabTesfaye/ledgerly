-- SEC: authz-household
-- Every query below that reads or changes household data takes household_id and
-- filters on it, so an ID from another household matches nothing.

-- name: CreateHousehold :one
INSERT INTO households (id, name, currency) VALUES ($1, $2, $3)
RETURNING *;

-- name: ListHouseholdsForUser :many
SELECT h.id, h.name, h.currency, h.created_at, m.role
FROM households h
JOIN memberships m ON m.household_id = h.id
WHERE m.user_id = $1
ORDER BY h.created_at, h.id;

-- name: GetHouseholdForMember :one
SELECT h.id, h.name, h.currency, h.created_at, m.role
FROM households h
JOIN memberships m ON m.household_id = h.id
WHERE h.id = sqlc.arg(household_id) AND m.user_id = sqlc.arg(user_id);

-- Serialises membership changes so two requests cannot remove the last owner.
-- name: LockHousehold :one
SELECT id FROM households WHERE id = $1 FOR UPDATE;

-- name: RenameHousehold :exec
UPDATE households SET name = $2 WHERE id = $1;

-- name: DeleteHousehold :exec
DELETE FROM households WHERE id = $1;

-- name: AddMembership :exec
INSERT INTO memberships (household_id, user_id, role) VALUES ($1, $2, $3);

-- name: GetMembership :one
SELECT * FROM memberships WHERE household_id = $1 AND user_id = $2;

-- name: ListMembers :many
SELECT u.id, u.display_name, u.email, m.role, m.joined_at
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.household_id = $1
ORDER BY m.joined_at, u.id;

-- name: CountOwners :one
SELECT count(*) FROM memberships WHERE household_id = $1 AND role = 'owner';

-- name: SetMemberRole :exec
UPDATE memberships SET role = $3 WHERE household_id = $1 AND user_id = $2;

-- name: RemoveMembership :exec
DELETE FROM memberships WHERE household_id = $1 AND user_id = $2;

-- name: CreateInvite :one
INSERT INTO invites (id, household_id, code_hash, email, created_by, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListPendingInvites :many
SELECT id, email, created_at, expires_at FROM invites
WHERE household_id = $1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at > now()
ORDER BY created_at DESC, id;

-- name: RevokeInvite :execrows
UPDATE invites SET revoked_at = now()
WHERE id = $1 AND household_id = $2 AND used_at IS NULL AND revoked_at IS NULL;

-- SEC: invite-single-use
-- One atomic statement: a code can only be claimed once, even under concurrency.
-- name: ClaimInvite :one
UPDATE invites SET used_at = now(), used_by = sqlc.arg(user_id)
WHERE code_hash = sqlc.arg(code_hash)
  AND used_at IS NULL AND revoked_at IS NULL AND expires_at > now()
RETURNING id, household_id;

-- SEC: invite-revoke-on-demotion
-- Used when an owner is demoted, removed or leaves, so codes they minted die with their role.
-- name: RevokeInvitesByCreator :exec
UPDATE invites SET revoked_at = now()
WHERE household_id = $1 AND created_by = $2 AND used_at IS NULL AND revoked_at IS NULL;

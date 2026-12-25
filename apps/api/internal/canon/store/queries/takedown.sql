-- name: InsertTakedown :one
INSERT INTO canon.takedown (notice_id, scope, entity, entity_id, asset_hash, reason, created_by, created_at, exclude_host)
VALUES (@notice_id, @scope, @entity, @entity_id, @asset_hash, @reason, @created_by, @created_at, @exclude_host)
RETURNING *;

-- name: TakedownByID :one
SELECT * FROM canon.takedown WHERE id = @id;

-- name: RestoreTakedown :exec
UPDATE canon.takedown SET restored_at = @restored_at, restored_by = @restored_by, restore_note = @restore_note WHERE id = @id;

-- name: ActiveTakedown :one
SELECT * FROM canon.takedown
WHERE entity = @entity AND entity_id = @entity_id AND scope = @scope AND restored_at IS NULL
ORDER BY id LIMIT 1;

-- name: UnpushedTakedowns :many
SELECT * FROM canon.takedown WHERE pushed_at IS NULL ORDER BY id;

-- name: UnpushedRestores :many
SELECT * FROM canon.takedown
WHERE restored_at IS NOT NULL AND restore_pushed_at IS NULL AND pushed_at IS NOT NULL
ORDER BY id;

-- name: MarkTakedownPushed :exec
UPDATE canon.takedown SET pushed_at = @pushed_at WHERE id = @id;

-- name: MarkRestorePushed :exec
UPDATE canon.takedown SET restore_pushed_at = @restore_pushed_at WHERE id = @id;

-- name: InsertHold :exec
INSERT INTO canon.hold (entity, entity_id, reason, created_by, takedown_id, created_at)
VALUES (@entity, @entity_id, @reason, @created_by, @takedown_id, @created_at);

-- name: ReleaseHolds :exec
UPDATE canon.hold SET released_at = @released_at WHERE takedown_id = @takedown_id AND released_at IS NULL;

-- name: HeldOrgs :many
SELECT entity_id FROM canon.hold WHERE entity = 'org' AND released_at IS NULL;

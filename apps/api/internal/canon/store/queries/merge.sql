-- name: RepointRedirects :many
UPDATE canon.redirect SET new_id = @survivor WHERE entity = @entity AND new_id = @loser AND revoked_at IS NULL RETURNING id;

-- name: InsertMergeRecord :one
INSERT INTO canon.merge_record (entity, loser_id, survivor_id, "by", reason, loser_row, movements, created_at)
VALUES (@entity, @loser_id, @survivor_id, @by, @reason, @loser_row, @movements, @created_at)
RETURNING id;

-- name: MergeRecordByID :one
SELECT * FROM canon.merge_record WHERE id = @id;

-- name: MarkMergeUndone :exec
UPDATE canon.merge_record SET undone_at = @undone_at, undone_by = @undone_by WHERE id = @id;

-- name: InsertRedirect :exec
INSERT INTO canon.redirect (entity, old_id, new_id, merge_id, created_at) VALUES (@entity, @old_id, @new_id, @merge_id, @created_at);

-- name: RevokeRedirects :exec
UPDATE canon.redirect SET revoked_at = @revoked_at WHERE merge_id = @merge_id AND revoked_at IS NULL;

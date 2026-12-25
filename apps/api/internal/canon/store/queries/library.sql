-- name: PartExists :one
SELECT EXISTS (SELECT 1 FROM canon.work_part WHERE id = @id);

-- name: SetPartProgress :exec
INSERT INTO canon.library_part_progress (actor_uid, part_id, state, updated_at) VALUES (@actor_uid, @part_id, @state, @updated_at)
ON CONFLICT (actor_uid, part_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at;

-- name: DeletePartProgress :execrows
DELETE FROM canon.library_part_progress WHERE actor_uid = @actor_uid AND part_id = @part_id;

-- name: InsertTombstone :exec
INSERT INTO canon.library_tombstone (actor_uid, kind, subject_id, deleted_at) VALUES (@actor_uid, @kind, @subject_id, @deleted_at);

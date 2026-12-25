-- name: CommitKeyByID :one
SELECT * FROM canon.commit_key WHERE id = @id;

-- name: InsertCommitKey :exec
INSERT INTO canon.commit_key (id, ids, batch, created_at) VALUES (@id, @ids, @batch, @created_at);

-- name: DeleteCommitKeysOfBatch :exec
DELETE FROM canon.commit_key WHERE batch = @batch;

-- name: InsertRevision :exec
INSERT INTO canon.revision (entity, entity_id, action, actor_kind, actor_key, reviewed_by, batch, undoes, note, changes, root_entity, root_id, created_at)
VALUES (@entity, @entity_id, @action, @actor_kind, @actor_key, @reviewed_by, @batch, @undoes, @note, @changes, @root_entity, @root_id, @created_at);

-- name: IsHeld :one
SELECT EXISTS (SELECT 1 FROM canon.hold WHERE entity = @entity AND entity_id = @entity_id AND released_at IS NULL);

-- name: RedirectedTo :one
SELECT new_id FROM canon.redirect WHERE entity = @entity AND old_id = @old_id AND revoked_at IS NULL ORDER BY id DESC LIMIT 1;

-- name: WorkMedium :one
SELECT medium FROM canon.work WHERE id = @id;

-- name: CoverOfAnotherVolume :one
SELECT o.id FROM canon.release o
WHERE o.cover_image = @image::text AND o.id <> @release_id
AND NOT EXISTS (SELECT 1 FROM canon.release_content m JOIN canon.release_content t
	ON t.work_id = m.work_id AND t.part_id IS NOT DISTINCT FROM m.part_id
	WHERE m.release_id = @release_id AND t.release_id = o.id)
ORDER BY o.id LIMIT 1;

-- name: RevisionsToUndo :many
SELECT * FROM canon.revision
WHERE batch = @batch AND action IN ('create', 'update', 'remove') AND undoes = 0
ORDER BY id DESC;

-- name: BatchesSince :many
SELECT batch FROM canon.revision
WHERE actor_key = @actor_key AND created_at >= @since AND batch <> '' AND action IN ('create', 'update')
ORDER BY id DESC;

-- name: LaterUpdates :many
SELECT id, changes FROM canon.revision
WHERE entity = @entity AND entity_id = @entity_id AND id > @after AND action = 'update' AND batch <> @batch
ORDER BY id;

-- name: IsUndone :one
SELECT EXISTS (SELECT 1 FROM canon.revision WHERE undoes = @revision_id);

-- name: RecentCommitsTakenBack :one
WITH recent AS (
	SELECT v.batch, max(v.id) AS last FROM canon.revision v WHERE v.actor_kind = 'agent' AND v.actor_key = @actor_key AND v.batch <> ''
	GROUP BY v.batch ORDER BY last DESC LIMIT @max_rows::bigint)
SELECT count(*) AS total, count(*) FILTER (WHERE EXISTS (SELECT 1 FROM canon.revision u JOIN canon.revision r ON u.undoes = r.id
	WHERE r.batch = recent.batch AND u.actor_kind = 'human' AND u.action IN ('undo', 'remove'))) AS taken FROM recent;

-- name: ProgramStateByID :one
SELECT * FROM canon.program_state WHERE id = @id;

-- name: ProgramStates :many
SELECT * FROM canon.program_state;

-- name: SetProgramState :exec
INSERT INTO canon.program_state (id, mode, note, set_by, updated_at) VALUES (@id, @mode, @note, @set_by, @updated_at)
ON CONFLICT (id) DO UPDATE SET mode = excluded.mode, note = excluded.note, set_by = excluded.set_by, updated_at = excluded.updated_at;

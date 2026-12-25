-- name: WasRemoved :one
SELECT EXISTS (SELECT 1 FROM canon.revision WHERE entity = @entity AND entity_id = @entity_id AND action = 'remove');

-- name: TakenDown :many
SELECT entity_id FROM canon.takedown WHERE entity = @entity AND scope = 'entity' AND restored_at IS NULL AND entity_id = ANY(@ids::bigint[]);

-- name: RevisionsOfBatch :many
SELECT * FROM canon.revision WHERE batch = @batch AND id < @before ORDER BY id DESC LIMIT @max_rows::bigint;

-- name: RevisionsOfRoot :many
SELECT * FROM canon.revision WHERE root_entity = @entity AND root_id = @entity_id AND id < @before ORDER BY id DESC LIMIT @max_rows::bigint;

-- name: RevisionsOfEntity :many
SELECT * FROM canon.revision WHERE entity = @entity AND entity_id = @entity_id AND id < @before ORDER BY id DESC LIMIT @max_rows::bigint;

-- name: UndoneAmong :many
SELECT DISTINCT undoes FROM canon.revision WHERE undoes = ANY(@ids::bigint[]);

-- name: WritesOf :many
SELECT id, changes FROM canon.revision
WHERE entity = @entity AND entity_id = @entity_id AND action IN ('create', 'update', 'undo')
ORDER BY id DESC;

-- name: ChangesAfter :many
SELECT * FROM canon.revision WHERE id > @after AND root_entity <> '' ORDER BY id LIMIT @max_rows::bigint;

-- name: ChangesOfEntityAfter :many
SELECT * FROM canon.revision WHERE id > @after AND root_entity <> '' AND root_entity = @entity ORDER BY id LIMIT @max_rows::bigint;

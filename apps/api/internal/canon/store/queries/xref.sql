-- name: XrefsByRefs :many
SELECT * FROM canon.xref_link
WHERE (source, external_id) IN (SELECT unnest(@sources::text[]), unnest(@external_ids::text[]))
ORDER BY source, external_id, id LIMIT @max_rows::bigint;

-- name: XrefsByEntities :many
SELECT * FROM canon.xref_link WHERE entity = @entity AND entity_id = ANY(@ids::bigint[])
ORDER BY source, external_id, id LIMIT @max_rows::bigint;

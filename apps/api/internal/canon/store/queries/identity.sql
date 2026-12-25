-- name: IdentityOwners :many
SELECT DISTINCT entity_id FROM canon.identity_key
WHERE entity = @entity AND key = ANY(@keys::text[]) AND medium = @medium AND entity_id <> @self AND kind <> 'authority'
ORDER BY 1;

-- name: AliasByAuthority :one
SELECT entity_id FROM canon.identity_key
WHERE entity = 'person_alias' AND kind = 'authority' AND key = @authority
ORDER BY 1 LIMIT 1;

-- name: LockIdentityKey :exec
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 0));

-- name: SearchNames :many
SELECT entity_id FROM canon.identity_key
WHERE entity = @entity AND kind <> 'authority' AND key ~ @pattern::text AND (@medium::text = '' OR medium = @medium::text)
GROUP BY entity_id
ORDER BY min(CASE WHEN key ~ ('^(' || @pattern::text || ')$') THEN 0 WHEN key ~ ('^(' || @pattern::text || ')') THEN 1 ELSE 2 END), min(length(key)), entity_id
LIMIT @max_rows::bigint;

-- name: DropNameKeys :exec
DELETE FROM canon.identity_key WHERE entity = @entity AND entity_id = @entity_id AND kind <> 'authority';

-- name: DropIdentityKeys :exec
DELETE FROM canon.identity_key WHERE entity = @entity AND entity_id = @entity_id;

-- name: AddIdentityKey :exec
INSERT INTO canon.identity_key (entity, entity_id, kind, key, medium) VALUES (@entity, @entity_id, @kind, @key, @medium)
ON CONFLICT (entity, entity_id, kind, key) DO NOTHING;

-- name: WorkNames :many
SELECT t.text, w.medium FROM canon.work_title t JOIN canon.work w ON w.id = t.work_id WHERE t.work_id = @work_id;

-- name: WorkTitleTexts :many
SELECT text FROM canon.work_title WHERE work_id = @work_id;

-- name: AliasNames :many
SELECT name FROM canon.person_alias WHERE id = @id;

-- name: OrgNameTexts :many
SELECT text FROM canon.org_name WHERE org_id = @org_id;

-- name: WorkLabel :one
SELECT COALESCE(string_agg(text, ' / ' ORDER BY position, id), '')::text AS label FROM canon.work_title WHERE work_id = @work_id;

-- name: OrgLabel :one
SELECT COALESCE(string_agg(text, ' / ' ORDER BY position, id), '')::text AS label FROM canon.org_name WHERE org_id = @org_id;

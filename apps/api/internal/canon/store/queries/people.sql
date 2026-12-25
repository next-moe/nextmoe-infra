-- name: PersonByID :one
SELECT * FROM canon.person WHERE id = @id;

-- name: PersonsByIDs :many
SELECT * FROM canon.person WHERE id = ANY(@ids::bigint[]) ORDER BY id LIMIT @max_rows::bigint;

-- name: PersonsByAliasIDs :many
SELECT * FROM canon.person WHERE id IN (SELECT person_id FROM canon.person_alias a WHERE a.id = ANY(@alias_ids::bigint[]))
ORDER BY id LIMIT @max_rows::bigint;

-- name: AliasesOfPersons :many
SELECT * FROM canon.person_alias WHERE person_id = ANY(@person_ids::bigint[]) ORDER BY id;

-- name: PersonsOfAliases :many
SELECT id, person_id FROM canon.person_alias WHERE id = ANY(@alias_ids::bigint[]);

-- name: CreditsOfAliases :many
SELECT id, role, work_id, part_id, release_id, alias_id FROM canon.credit WHERE alias_id = ANY(@alias_ids::bigint[]) ORDER BY id;

-- name: OrgByID :one
SELECT * FROM canon.org WHERE id = @id;

-- name: OrgsByIDs :many
SELECT * FROM canon.org WHERE id = ANY(@ids::bigint[]) AND (@kind::text = '' OR kind = @kind::text) ORDER BY id;

-- name: OrgsPage :many
SELECT * FROM canon.org WHERE id > @after AND (@kind::text = '' OR kind = @kind::text) ORDER BY id LIMIT @max_rows::bigint;

-- name: NamesOfOrgs :many
SELECT * FROM canon.org_name WHERE org_id = ANY(@org_ids::bigint[]) ORDER BY id;

-- name: PersonByID :one
SELECT * FROM canon.person WHERE id = @id;

-- name: PersonsByIDs :many
SELECT * FROM canon.person WHERE id = ANY(@ids::bigint[]) ORDER BY id LIMIT @max_rows::bigint;

-- name: PersonsByAliasIDs :many
SELECT * FROM canon.person WHERE id IN (SELECT person_id FROM canon.person_alias a WHERE a.id = ANY(@alias_ids::bigint[]))
ORDER BY id LIMIT @max_rows::bigint;

-- name: AliasesOfPersons :many
SELECT * FROM canon.person_alias WHERE person_id = ANY(@person_ids::bigint[]) ORDER BY id;

-- name: AliasesNamed :many
SELECT * FROM canon.person_alias WHERE name = @name ORDER BY id;

-- name: PersonsOfAliases :many
SELECT id, person_id FROM canon.person_alias WHERE id = ANY(@alias_ids::bigint[]);

-- name: CreditsOfAliases :many
SELECT c.id, c.role, c.work_id, c.part_id, c.release_id, c.alias_id, p.work_id AS part_work_id
FROM canon.credit c LEFT JOIN canon.work_part p ON p.id = c.part_id
WHERE c.alias_id = ANY(@alias_ids::bigint[]) ORDER BY c.id;

-- name: OrgByID :one
SELECT * FROM canon.org WHERE id = @id;

-- name: OrgsByIDs :many
SELECT * FROM canon.org WHERE id = ANY(@ids::bigint[]) AND (@kind::text = '' OR kind = @kind::text) ORDER BY id;

-- name: OrgsPage :many
SELECT * FROM canon.org WHERE id > @after AND (@kind::text = '' OR kind = @kind::text) ORDER BY id LIMIT @max_rows::bigint;

-- name: NamesOfOrgs :many
SELECT * FROM canon.org_name WHERE org_id = ANY(@org_ids::bigint[]) ORDER BY id;

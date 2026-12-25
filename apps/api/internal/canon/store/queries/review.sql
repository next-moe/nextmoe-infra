-- name: CalledWork :one
SELECT COALESCE(string_agg(text, ' / ' ORDER BY kind <> 'official', position, id), '')::text AS called FROM canon.work_title WHERE work_id = @work_id;

-- name: CalledPart :one
SELECT COALESCE(NULLIF(label, ''), kind || ' ' || COALESCE(ordinal::text, ''))::text AS called FROM canon.work_part WHERE id = @id;

-- name: CalledRelease :one
SELECT COALESCE(isbn13, jan, '')::text AS called FROM canon.book_release WHERE release_id = @release_id;

-- name: CalledPerson :one
SELECT COALESCE(string_agg(name, ' / ' ORDER BY id), '')::text AS called FROM canon.person_alias WHERE person_id = @person_id;

-- name: WorkFacts :many
SELECT ('part ' || COALESCE(NULLIF(p.label, ''), '(unlabelled)') || COALESCE(' released ' || p.released, ''))::text AS fact FROM canon.work_part p WHERE p.work_id = @work_id
UNION ALL SELECT (c.role || ' ' || a.name)::text FROM canon.credit c JOIN canon.person_alias a ON a.id = c.alias_id WHERE c.work_id = @work_id LIMIT 40;

-- name: AliasFacts :many
SELECT COALESCE(c.role || ' of ' || (SELECT string_agg(text, ' / ') FROM canon.work_title t WHERE t.work_id = c.work_id), '')::text AS fact
FROM canon.credit c WHERE c.alias_id = @alias_id::bigint AND c.work_id IS NOT NULL LIMIT 20;

-- name: OrgKinds :many
SELECT kind FROM canon.org WHERE id = @id;

-- name: WorkExists :one
SELECT EXISTS (SELECT 1 FROM canon.work WHERE id = @id);

-- name: PersonExists :one
SELECT EXISTS (SELECT 1 FROM canon.person WHERE id = @id);

-- name: PersonAliasExists :one
SELECT EXISTS (SELECT 1 FROM canon.person_alias WHERE id = @id);

-- name: OrgExists :one
SELECT EXISTS (SELECT 1 FROM canon.org WHERE id = @id);

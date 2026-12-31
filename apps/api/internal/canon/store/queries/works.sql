-- name: WorkByID :one
SELECT * FROM canon.work WHERE id = @id;

-- name: WorksByIDs :many
SELECT * FROM canon.work WHERE id = ANY(@ids::bigint[]) AND (@medium::text = '' OR medium = @medium::text) ORDER BY id;

-- name: WorksPage :many
SELECT * FROM canon.work WHERE id > @after AND (@medium::text = '' OR medium = @medium::text) ORDER BY id LIMIT @max_rows::bigint;

-- name: TitlesOfWorks :many
SELECT work_id, text, lang, kind, machine FROM canon.work_title WHERE work_id = ANY(@work_ids::bigint[]) ORDER BY position, id;

-- name: BooksOfWorks :many
SELECT work_id, category FROM canon.book_work WHERE work_id = ANY(@work_ids::bigint[]);

-- name: PartsOfWorks :many
SELECT * FROM canon.work_part WHERE work_id = ANY(@work_ids::bigint[]) ORDER BY id;

-- name: CreditsOn :many
SELECT c.id, c.role, c.work_id, c.part_id, c.release_id, c.alias_id, c.org_id, p.work_id AS part_work_id,
	a.name AS alias_name, a.latin AS alias_latin, a.person_id AS alias_person_id,
	COALESCE((SELECT n.text FROM canon.org_name n WHERE n.org_id = c.org_id ORDER BY n.position, n.id LIMIT 1), '')::text AS org_name
FROM canon.credit c LEFT JOIN canon.person_alias a ON a.id = c.alias_id LEFT JOIN canon.work_part p ON p.id = c.part_id
WHERE c.work_id = ANY(@work_ids::bigint[]) OR c.part_id = ANY(@part_ids::bigint[]) OR c.release_id = ANY(@release_ids::bigint[])
ORDER BY c.position, c.id;

-- name: PartReleasesOfWorks :many
SELECT part_id::bigint AS part_id, release_id FROM canon.release_content
WHERE work_id = ANY(@work_ids::bigint[]) AND part_id IS NOT NULL
ORDER BY release_id, id;

-- name: SilencedSynopses :many
SELECT entity_id FROM canon.takedown
WHERE scope = 'synopsis' AND entity = 'work' AND entity_id = ANY(@work_ids::bigint[]) AND restored_at IS NULL;

-- name: CoversOfReleases :many
SELECT id, lang, cover_image::text AS cover_image FROM canon.release
WHERE id = ANY(@ids::bigint[]) AND cover_image <> '' ORDER BY id;

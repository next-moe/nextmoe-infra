-- name: FaninCursorAfter :one
SELECT "after" FROM canon.fanin_cursor WHERE id = @id;

-- name: SetFaninCursor :exec
INSERT INTO canon.fanin_cursor (id, "after", updated_at) VALUES (@id, @after, @updated_at)
ON CONFLICT (id) DO UPDATE SET "after" = excluded."after", updated_at = excluded.updated_at;

-- name: ArchiveSnapshot :exec
INSERT INTO canon.evidence_snapshot (id, requested_url, final_url, host, fetched_at, lines, archived_at)
VALUES (@id, @requested_url, @final_url, @host, @fetched_at, @lines, @archived_at)
ON CONFLICT (id) DO NOTHING;

-- name: ArchiveRecord :exec
INSERT INTO canon.evidence_record (id, source, key, hash, fetched_at, fields, archived_at)
VALUES (@id, @source, @key, @hash, @fetched_at, @fields, @archived_at)
ON CONFLICT (id) DO NOTHING;

-- name: EvidenceSnapshotByID :one
SELECT * FROM canon.evidence_snapshot WHERE id = @id;

-- name: EvidenceRecordByID :one
SELECT * FROM canon.evidence_record WHERE id = @id;

-- name: OrgNamesToPush :many
SELECT text, org_id FROM canon.org_name ORDER BY id;

-- name: PersonAliasByID :one
SELECT * FROM canon.person_alias WHERE id = @id;

-- name: PersonIsCredited :one
SELECT EXISTS (SELECT 1 FROM canon.credit c JOIN canon.person_alias a ON a.id = c.alias_id
	WHERE c.work_id = @work_id::bigint AND a.person_id = @person_id);

-- A part that prints no mark has a NULL label: "converting NULL to string is
-- unsupported" stopped a whole fan-in.
-- name: PartLabels :many
SELECT label::text AS label FROM canon.work_part WHERE work_id = @work_id AND label IS NOT NULL ORDER BY id;

-- name: PartNames :one
SELECT COALESCE(label, '')::text AS label, COALESCE(subtitle, '')::text AS subtitle FROM canon.work_part WHERE id = @id;

-- name: CreditedNames :many
SELECT a.id, a.name, c.role FROM canon.credit c JOIN canon.person_alias a ON a.id = c.alias_id
WHERE c.work_id = @work_id::bigint ORDER BY c.id;

-- name: LabelsOfWork :many
SELECT DISTINCT b.label_id::bigint AS label_id FROM canon.book_release b
JOIN canon.release_content c ON c.release_id = b.release_id WHERE c.work_id = @work_id AND b.label_id IS NOT NULL;

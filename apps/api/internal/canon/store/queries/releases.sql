-- name: ReleaseByID :one
SELECT * FROM canon.release WHERE id = @id;

-- name: ReleasesByISBN :many
SELECT * FROM canon.release WHERE id IN (SELECT release_id FROM canon.book_release WHERE isbn13 = @isbn13::text)
ORDER BY id LIMIT @max_rows::bigint;

-- name: ReleasesByJAN :many
SELECT * FROM canon.release WHERE id IN (SELECT release_id FROM canon.book_release WHERE jan = @jan::text)
ORDER BY id LIMIT @max_rows::bigint;

-- name: ReleasesByIDs :many
SELECT * FROM canon.release WHERE id = ANY(@ids::bigint[]) ORDER BY id LIMIT @max_rows::bigint;

-- Dates compare at the precision each is stated in: 「2016-12」 falls inside
-- 2016-12-01 to 2016-12-31, which it would not as plain text.
-- name: ReleasesWithin :many
SELECT * FROM canon.release
WHERE id > @after AND released <> 'unknown'
AND released >= left(@released_from::text, length(released)) AND left(released, length(@released_to::text)) <= @released_to::text
ORDER BY id LIMIT @max_rows::bigint;

-- name: ReleasesOfMediumWithin :many
SELECT * FROM canon.release r
WHERE r.id > @after AND r.released <> 'unknown'
AND r.released >= left(@released_from::text, length(r.released)) AND left(r.released, length(@released_to::text)) <= @released_to::text
AND EXISTS (SELECT 1 FROM canon.release_content c JOIN canon.work w ON w.id = c.work_id WHERE c.release_id = r.id AND w.medium = @medium)
ORDER BY r.id LIMIT @max_rows::bigint;

-- name: BooksOfReleases :many
SELECT release_id, isbn13, jan, label_number, pages, publisher_id, label_id FROM canon.book_release WHERE release_id = ANY(@release_ids::bigint[]);

-- name: ContentsOfReleases :many
SELECT release_id, work_id, part_id, portion FROM canon.release_content WHERE release_id = ANY(@release_ids::bigint[]) ORDER BY id;

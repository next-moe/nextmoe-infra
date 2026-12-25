-- name: CoversToHost :many
SELECT DISTINCT r.cover_image::text AS cover_image FROM canon.release r
WHERE r.cover_image IS NOT NULL AND r.cover_image <> ''
AND NOT EXISTS (SELECT 1 FROM canon.hosted_image h WHERE h.source_hash = r.cover_image)
AND NOT EXISTS (SELECT 1 FROM canon.takedown t
	WHERE t.scope = 'asset' AND t.asset_hash = r.cover_image AND t.restored_at IS NULL)
ORDER BY 1;

-- name: ServedCovers :many
SELECT DISTINCT h.image_hash FROM canon.hosted_image h
WHERE EXISTS (SELECT 1 FROM canon.release r WHERE r.cover_image = h.source_hash)
AND NOT EXISTS (SELECT 1 FROM canon.takedown t
	WHERE t.scope = 'asset' AND t.asset_hash = h.source_hash AND t.restored_at IS NULL)
ORDER BY 1;

-- name: InsertHostedImage :exec
INSERT INTO canon.hosted_image (source_hash, image_hash, width, height, created_at)
VALUES (@source_hash, @image_hash, @width, @height, @created_at);

-- name: HostedImages :many
SELECT * FROM canon.hosted_image WHERE source_hash = ANY(@hashes::text[]) ORDER BY id;

-- name: TakenDownAssets :many
SELECT asset_hash::text AS asset_hash FROM canon.takedown
WHERE scope = 'asset' AND asset_hash = ANY(@hashes::text[]) AND restored_at IS NULL;

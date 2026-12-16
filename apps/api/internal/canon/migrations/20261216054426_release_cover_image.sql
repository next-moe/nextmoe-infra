-- +goose Up
-- The cover moves from a publisher URL (cover_url, kept as provenance and never
-- served) to the hash of the image bytes ingest archived, which canon re-hosts.
-- Existing rows keep a NULL cover_image; no cover is copied from cover_url.
-- modify "release" table
ALTER TABLE "release" ADD COLUMN "cover_image" character varying NULL;

-- +goose Down
-- reverse: modify "release" table
ALTER TABLE "release" DROP COLUMN "cover_image";

-- +goose Up
-- A work's content_rating defaulted to all_ages, so a light novel whose
-- publisher printed no age mark read as judged all-ages. The default becomes
-- unrated, and all_ages now needs a printed mark or a person's judgement.
-- modify "work" table
ALTER TABLE "work" ALTER COLUMN "content_rating" SET DEFAULT 'unrated';
-- Existing rows: every all_ages so far is the old default, never a cited
-- value (field_state holds no content_rating entry), so those become unrated.
-- A row whose rating a changeset did set keeps it.
UPDATE "work" SET "content_rating" = 'unrated' WHERE "content_rating" = 'all_ages' AND "field_state" -> 'content_rating' IS NULL;

-- +goose Down
-- The update is not reversed: after it, an unrated row cannot be told apart
-- from one fan-in later wrote as unrated.
-- reverse: modify "work" table
ALTER TABLE "work" ALTER COLUMN "content_rating" SET DEFAULT 'all_ages';

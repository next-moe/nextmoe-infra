-- +goose Up
-- A translated edition prints a title and a volume number of its own, and
-- neither had a place: 「驚爆危機 (8)」 is the Japanese volume 4上, whose label
-- and subtitle are all a reader was shown. Existing rows stay NULL; ingest
-- fills them the next time it sends the edition.
ALTER TABLE "release" ADD COLUMN "title" character varying NULL;

-- +goose Down
ALTER TABLE "release" DROP COLUMN "title";

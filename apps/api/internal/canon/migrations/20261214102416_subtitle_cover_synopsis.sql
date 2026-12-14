-- +goose Up
-- modify "release" table
ALTER TABLE "release" ADD COLUMN "cover_url" character varying NULL;
-- modify "work" table
ALTER TABLE "work" ADD COLUMN "synopsis" character varying NULL;
-- modify "work_part" table
ALTER TABLE "work_part" ADD COLUMN "subtitle" character varying NULL;

-- +goose Down
-- reverse: modify "work_part" table
ALTER TABLE "work_part" DROP COLUMN "subtitle";
-- reverse: modify "work" table
ALTER TABLE "work" DROP COLUMN "synopsis";
-- reverse: modify "release" table
ALTER TABLE "release" DROP COLUMN "cover_url";

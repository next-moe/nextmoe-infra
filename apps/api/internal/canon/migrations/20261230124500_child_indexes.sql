-- +goose Up
-- The first migration gave no foreign key an index, so reading one work, one
-- edition or one person scanned every child table whole: 5.4 ms a work with
-- 5,522 works, 0.5 ms with these. Indexes only; no row changes.
CREATE INDEX "book_release_label_id" ON "book_release" ("label_id");
CREATE INDEX "book_release_publisher_id" ON "book_release" ("publisher_id");
CREATE INDEX "credit_alias_id" ON "credit" ("alias_id");
CREATE INDEX "credit_org_id" ON "credit" ("org_id");
CREATE INDEX "credit_part_id" ON "credit" ("part_id");
CREATE INDEX "credit_release_id" ON "credit" ("release_id");
CREATE INDEX "credit_work_id" ON "credit" ("work_id");
CREATE INDEX "library_part_progress_part_id" ON "library_part_progress" ("part_id");
CREATE INDEX "org_parent_id" ON "org" ("parent_id");
CREATE INDEX "org_name_org_id" ON "org_name" ("org_id");
CREATE INDEX "person_alias_person_id" ON "person_alias" ("person_id");
CREATE INDEX "release_content_part_id" ON "release_content" ("part_id");
CREATE INDEX "release_content_release_id" ON "release_content" ("release_id");
CREATE INDEX "release_content_work_id" ON "release_content" ("work_id");
CREATE INDEX "work_part_parent_id" ON "work_part" ("parent_id");
CREATE INDEX "work_part_work_id" ON "work_part" ("work_id");
CREATE INDEX "work_title_work_id" ON "work_title" ("work_id");

-- +goose Down
DROP INDEX "work_title_work_id";
DROP INDEX "work_part_work_id";
DROP INDEX "work_part_parent_id";
DROP INDEX "release_content_work_id";
DROP INDEX "release_content_release_id";
DROP INDEX "release_content_part_id";
DROP INDEX "person_alias_person_id";
DROP INDEX "org_name_org_id";
DROP INDEX "org_parent_id";
DROP INDEX "library_part_progress_part_id";
DROP INDEX "credit_work_id";
DROP INDEX "credit_release_id";
DROP INDEX "credit_part_id";
DROP INDEX "credit_org_id";
DROP INDEX "credit_alias_id";
DROP INDEX "book_release_publisher_id";
DROP INDEX "book_release_label_id";

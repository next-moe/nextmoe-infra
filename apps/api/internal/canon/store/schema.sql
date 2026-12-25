-- Read by sqlc only, after the goose migrations: those name their tables
-- unqualified and run with search_path=canon, which sqlc does not follow
-- (it puts them in public), while the queries say canon.<table>.
CREATE SCHEMA canon;
ALTER TABLE book_release SET SCHEMA canon;
ALTER TABLE book_work SET SCHEMA canon;
ALTER TABLE commit_key SET SCHEMA canon;
ALTER TABLE credit SET SCHEMA canon;
ALTER TABLE evidence_record SET SCHEMA canon;
ALTER TABLE evidence_snapshot SET SCHEMA canon;
ALTER TABLE fanin_cursor SET SCHEMA canon;
ALTER TABLE hold SET SCHEMA canon;
ALTER TABLE hosted_image SET SCHEMA canon;
ALTER TABLE identity_key SET SCHEMA canon;
ALTER TABLE library_part_progress SET SCHEMA canon;
ALTER TABLE library_tombstone SET SCHEMA canon;
ALTER TABLE merge_record SET SCHEMA canon;
ALTER TABLE org SET SCHEMA canon;
ALTER TABLE org_name SET SCHEMA canon;
ALTER TABLE patrol SET SCHEMA canon;
ALTER TABLE person SET SCHEMA canon;
ALTER TABLE person_alias SET SCHEMA canon;
ALTER TABLE program_state SET SCHEMA canon;
ALTER TABLE redirect SET SCHEMA canon;
ALTER TABLE release SET SCHEMA canon;
ALTER TABLE release_content SET SCHEMA canon;
ALTER TABLE revision SET SCHEMA canon;
ALTER TABLE takedown SET SCHEMA canon;
ALTER TABLE title_verdict SET SCHEMA canon;
ALTER TABLE todo SET SCHEMA canon;
ALTER TABLE work SET SCHEMA canon;
ALTER TABLE work_part SET SCHEMA canon;
ALTER TABLE work_title SET SCHEMA canon;
ALTER TABLE xref_link SET SCHEMA canon;

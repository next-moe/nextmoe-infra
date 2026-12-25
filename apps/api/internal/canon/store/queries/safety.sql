-- name: TitleSets :many
SELECT w.id, json_agg(DISTINCT t.text) AS titles FROM canon.work w
JOIN canon.work_title t ON t.work_id = w.id GROUP BY w.id ORDER BY w.id;

-- name: TitleVerdicts :many
SELECT * FROM canon.title_verdict;

-- name: SetTitleVerdict :exec
INSERT INTO canon.title_verdict (id, class, confidence, model, prompt_version, judged_at)
VALUES (@id, @class, @confidence, @model, @prompt_version, @judged_at)
ON CONFLICT (id) DO UPDATE SET class = excluded.class, confidence = excluded.confidence, model = excluded.model,
	prompt_version = excluded.prompt_version, judged_at = excluded.judged_at;

-- name: WorkSafety :one
SELECT display_safety, field_state, version FROM canon.work WHERE id = @id;

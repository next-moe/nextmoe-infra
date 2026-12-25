-- name: TodoByID :one
SELECT * FROM canon.todo WHERE id = @id;

-- name: TodoBySubject :one
SELECT id, waiting FROM canon.todo WHERE subject_key = @subject_key;

-- name: SettlementOf :one
SELECT resolution FROM canon.todo WHERE subject_key = @subject_key AND state IN ('done', 'rejected');

-- name: UnansweredTodos :many
SELECT id, source, waiting, resolution FROM canon.todo
WHERE NOT answered AND state IN ('done', 'rejected') AND starts_with(source, @source_prefix::text)
ORDER BY id;

-- name: TodosPage :many
SELECT * FROM canon.todo WHERE state = @state AND kind = ANY(@kinds::text[]) AND id > @after
ORDER BY id LIMIT @max_rows::bigint;

-- name: DoneTodos :many
SELECT id, resolution FROM canon.todo WHERE state = 'done' ORDER BY id;

-- name: InsertTodo :exec
INSERT INTO canon.todo (kind, subject_key, group_key, program, detail, source, waiting, suggestion, changeset, questions, created_at, updated_at)
VALUES (@kind, @subject_key, @group_key, @program, @detail, @source, @waiting, @suggestion, @changeset, @questions, @now, @now);

-- name: ReopenTodo :exec
UPDATE canon.todo SET state = 'open', kind = @kind, detail = @detail, source = @source, waiting = @waiting,
	suggestion = @suggestion, changeset = @changeset, questions = @questions, answered = false, updated_at = @updated_at
WHERE id = @id;

-- name: SupersedeGroup :exec
UPDATE canon.todo SET state = 'superseded', answered = true, updated_at = @updated_at
WHERE group_key = @group_key AND state = 'open' AND subject_key <> @subject_key;

-- name: WithdrawGroup :exec
UPDATE canon.todo SET state = 'superseded', answered = true, updated_at = @updated_at WHERE group_key = @group_key AND state = 'open';

-- name: MarkTodosAnswered :exec
UPDATE canon.todo SET answered = true, updated_at = @updated_at WHERE id = ANY(@ids::bigint[]);

-- name: SettleTodo :exec
UPDATE canon.todo SET state = @state, resolved_by = @resolved_by, resolution = @resolution, updated_at = @updated_at WHERE id = @id;

-- name: UnsettleTodo :exec
UPDATE canon.todo SET state = 'rejected', answered = false, resolution = @resolution, updated_at = @updated_at WHERE id = @id;

-- name: AskAgain :exec
UPDATE canon.todo SET kind = @kind, questions = @questions, detail = @detail, updated_at = @updated_at WHERE id = @id;

-- name: SetTodoNotes :exec
UPDATE canon.todo SET notes = @notes, updated_at = @updated_at WHERE id = @id;

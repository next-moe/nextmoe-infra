-- name: TodosByState :many
SELECT state, count(*) AS n FROM canon.todo WHERE program = @program GROUP BY state;

-- name: CommitsOfAgent :one
WITH b AS (SELECT v.batch, max(v.created_at) AS at FROM canon.revision v
	WHERE v.actor_kind = 'agent' AND v.actor_key = @actor_key AND v.batch <> '' GROUP BY v.batch)
SELECT count(*) AS commits, max(at) AS last_write,
	count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM canon.patrol x WHERE x.batch = b.batch)) AS unpatrolled,
	count(*) FILTER (WHERE EXISTS (SELECT 1 FROM canon.revision r JOIN canon.revision u ON u.undoes = r.id
		WHERE r.batch = b.batch AND u.actor_kind = 'human')) AS undone FROM b;

-- name: IsAgentCommit :one
SELECT EXISTS (SELECT 1 FROM canon.revision WHERE batch = @batch AND actor_kind = 'agent');

-- name: MarkPatrolled :exec
INSERT INTO canon.patrol (batch, "by", at) VALUES (@batch, @by, @at) ON CONFLICT (batch) DO NOTHING;

-- name: UnpatrolledBatches :many
SELECT r.batch, min(r.id)::bigint AS first_id FROM canon.revision r
WHERE r.actor_kind = 'agent' AND r.batch <> '' AND r.actor_key LIKE @actor_key
AND NOT EXISTS (SELECT 1 FROM canon.patrol x WHERE x.batch = r.batch)
GROUP BY r.batch HAVING min(r.id) > @after::bigint ORDER BY 2 LIMIT @max_rows::bigint;

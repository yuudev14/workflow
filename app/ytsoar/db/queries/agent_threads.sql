-- name: UpsertAgentThread :exec
-- A known session keeps its first title and only moves up the list.
INSERT INTO agent_threads (user_id, thread_id, title)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, thread_id) DO UPDATE SET updated_at = NOW();

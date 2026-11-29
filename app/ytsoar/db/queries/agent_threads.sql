-- name: UpsertAgentThread :exec
-- A known session keeps its first title and only moves up the list.
INSERT INTO agent_threads (user_id, thread_id, title)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, thread_id) DO UPDATE SET updated_at = NOW();

-- name: GetAgentThread :one
SELECT thread_id, title, created_at, updated_at FROM agent_threads
WHERE user_id = $1 AND thread_id = $2;

-- name: AddAgentMessage :exec
INSERT INTO agent_messages (user_id, thread_id, role, content)
VALUES ($1, $2, $3, $4);

-- name: ListAgentMessages :many
SELECT role, content, created_at FROM agent_messages
WHERE user_id = $1 AND thread_id = $2
ORDER BY id;

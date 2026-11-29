-- +goose Up
-- The list of chat sessions. The agent keeps the messages. The thread id comes from the UI, so
-- the key has the user id too: a user cannot take the id of another user.
CREATE TABLE agent_threads (
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    thread_id UUID NOT NULL,
    title TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, thread_id)
);
CREATE INDEX agent_threads_recent_idx ON agent_threads (user_id, updated_at DESC);

-- +goose Down
DROP TABLE agent_threads;

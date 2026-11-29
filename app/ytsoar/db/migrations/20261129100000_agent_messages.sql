-- +goose Up
-- The messages of each chat session. The agent keeps nothing: Go sends the history with each message.
CREATE TABLE agent_messages (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id UUID NOT NULL,
    thread_id UUID NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    content TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    FOREIGN KEY (user_id, thread_id) REFERENCES agent_threads (user_id, thread_id) ON DELETE CASCADE
);
CREATE INDEX agent_messages_thread_idx ON agent_messages (user_id, thread_id, id);

-- +goose Down
DROP TABLE agent_messages;

package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	AgentRoleUser      = "user"
	AgentRoleAssistant = "assistant"
)

// AgentThread is one chat session of a user.
type AgentThread struct {
	ThreadID  uuid.UUID `json:"thread_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AgentMessage struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type AgentThreadDetail struct {
	AgentThread
	Messages []AgentMessage `json:"messages"`
}

package domain

import (
	"time"

	"github.com/google/uuid"
)

// AgentThread is one chat session of a user. The agent keeps its messages.
type AgentThread struct {
	ThreadID  uuid.UUID `json:"thread_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

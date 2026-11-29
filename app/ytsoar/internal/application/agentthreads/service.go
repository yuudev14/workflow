// Package agentthreads keeps the list of chat sessions of each user. The agent service keeps
// the messages of each chat.
package agentthreads

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/yuudev14/ytsoar/internal/domain"
	"github.com/yuudev14/ytsoar/internal/types"
)

//go:generate mockgen -destination=mocks/ports_mock.go -package=mocks . ThreadRepository

const titleLength = 80

type ThreadRepository interface {
	// Upsert saves a new session. A known session only moves up the list and keeps its title.
	Upsert(ctx context.Context, userID, threadID uuid.UUID, title string) error
	List(ctx context.Context, userID uuid.UUID, offset, limit int) ([]domain.AgentThread, error)
	Count(ctx context.Context, userID uuid.UUID) (int, error)
}

type Service struct {
	repo ThreadRepository
}

func NewService(repo ThreadRepository) *Service {
	return &Service{repo: repo}
}

// Touch saves the session of a chat. The first message is the title.
func (s *Service) Touch(ctx context.Context, userID, threadID uuid.UUID, message string) error {
	return s.repo.Upsert(ctx, userID, threadID, title(message))
}

func title(message string) string {
	runes := []rune(strings.Join(strings.Fields(message), " "))
	if len(runes) > titleLength {
		runes = runes[:titleLength]
	}
	return string(runes)
}

// ListQuery pages like the other offset lists: offset and limit, answered as entries and total.
type ListQuery struct {
	Offset int `form:"offset,default=0" binding:"min=0"`
	Limit  int `form:"limit,default=50" binding:"min=1,max=200"`
}

// List returns the sessions of the user, the newest first.
func (s *Service) List(ctx context.Context, userID uuid.UUID, q ListQuery) (types.Entries[domain.AgentThread], error) {
	list, err := s.repo.List(ctx, userID, q.Offset, q.Limit)
	if err != nil {
		return types.Entries[domain.AgentThread]{}, err
	}
	total, err := s.repo.Count(ctx, userID)
	if err != nil {
		return types.Entries[domain.AgentThread]{}, err
	}
	return types.Entries[domain.AgentThread]{Entries: list, Total: total}, nil
}

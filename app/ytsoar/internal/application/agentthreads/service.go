// Package agentthreads keeps the chat sessions and the messages of each user. The agent service
// keeps nothing: it gets the history with each message.
package agentthreads

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/yuudev14/ytsoar/internal/application/contracts"
	"github.com/yuudev14/ytsoar/internal/domain"
	"github.com/yuudev14/ytsoar/internal/domain/apperr"
	"github.com/yuudev14/ytsoar/internal/types"
)

//go:generate mockgen -destination=mocks/ports_mock.go -package=mocks . ThreadRepository

const titleLength = 80

var ErrThreadNotFound = apperr.New(apperr.NotFound, "chat is not found")

type ThreadRepository interface {
	// Upsert saves a new session. A known session only moves up the list and keeps its title.
	Upsert(ctx context.Context, userID, threadID uuid.UUID, title string) error
	AddMessage(ctx context.Context, userID, threadID uuid.UUID, role, content string) error
	// Messages returns the messages of a session, the oldest first. A session with no row has none.
	Messages(ctx context.Context, userID, threadID uuid.UUID) ([]domain.AgentMessage, error)
	// Get returns ErrThreadNotFound when the user has no session with this id.
	Get(ctx context.Context, userID, threadID uuid.UUID) (domain.AgentThread, error)
	List(ctx context.Context, userID uuid.UUID, offset, limit int) ([]domain.AgentThread, error)
	Count(ctx context.Context, userID uuid.UUID) (int, error)
}

type Service struct {
	repo ThreadRepository
	tx   contracts.TxManager
}

func NewService(repo ThreadRepository, tx contracts.TxManager) *Service {
	return &Service{repo: repo, tx: tx}
}

// History returns the earlier messages of a chat. It is the context for the next message.
func (s *Service) History(ctx context.Context, userID, threadID uuid.UUID) ([]domain.AgentMessage, error) {
	return s.repo.Messages(ctx, userID, threadID)
}

// Begin saves the session and the message of the user. The first message is the title.
func (s *Service) Begin(ctx context.Context, userID, threadID uuid.UUID, message string) error {
	return s.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := s.repo.Upsert(ctx, userID, threadID, title(message)); err != nil {
			return err
		}
		return s.repo.AddMessage(ctx, userID, threadID, domain.AgentRoleUser, message)
	})
}

// Reply saves the answer of the assistant.
func (s *Service) Reply(ctx context.Context, userID, threadID uuid.UUID, text string) error {
	return s.repo.AddMessage(ctx, userID, threadID, domain.AgentRoleAssistant, text)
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

// Get returns one session with its messages.
func (s *Service) Get(ctx context.Context, userID, threadID uuid.UUID) (domain.AgentThreadDetail, error) {
	thread, err := s.repo.Get(ctx, userID, threadID)
	if err != nil {
		return domain.AgentThreadDetail{}, err
	}
	messages, err := s.repo.Messages(ctx, userID, threadID)
	if err != nil {
		return domain.AgentThreadDetail{}, err
	}
	return domain.AgentThreadDetail{AgentThread: thread, Messages: messages}, nil
}

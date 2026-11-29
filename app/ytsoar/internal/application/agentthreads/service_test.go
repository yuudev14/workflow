package agentthreads_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/yuudev14/ytsoar/internal/application/agentthreads"
	"github.com/yuudev14/ytsoar/internal/application/agentthreads/mocks"
	"github.com/yuudev14/ytsoar/internal/domain"
)

type fakeTx struct{}

func (fakeTx) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func newService(t *testing.T) (*agentthreads.Service, *mocks.MockThreadRepository) {
	repo := mocks.NewMockThreadRepository(gomock.NewController(t))
	return agentthreads.NewService(repo, fakeTx{}), repo
}

func TestBegin(t *testing.T) {
	userID, threadID := uuid.New(), uuid.New()
	cases := []struct {
		name    string
		message string
		title   string
	}{
		{"uses the message as the title", "Why did the run fail?", "Why did the run fail?"},
		{"collapses spaces and new lines", "first  question\n\there ", "first question here"},
		{"cuts a long message at 80 characters", strings.Repeat("a", 200), strings.Repeat("a", 80)},
		{"cuts at a character and not at a byte", strings.Repeat("é", 200), strings.Repeat("é", 80)},
	}

	for _, tc := range cases {
		t.Run("saves the session and the message and "+tc.name, func(t *testing.T) {
			svc, repo := newService(t)
			gomock.InOrder(
				repo.EXPECT().Upsert(gomock.Any(), userID, threadID, tc.title).Return(nil),
				repo.EXPECT().AddMessage(gomock.Any(), userID, threadID, domain.AgentRoleUser, tc.message).Return(nil),
			)

			require.NoError(t, svc.Begin(context.Background(), userID, threadID, tc.message))
		})
	}

	t.Run("saves no message when the session cannot be saved", func(t *testing.T) {
		svc, repo := newService(t)
		failure := errors.New("database is down")
		repo.EXPECT().Upsert(gomock.Any(), userID, threadID, "hi").Return(failure)

		assert.ErrorIs(t, svc.Begin(context.Background(), userID, threadID, "hi"), failure)
	})
}

func TestReply(t *testing.T) {
	userID, threadID := uuid.New(), uuid.New()
	svc, repo := newService(t)
	repo.EXPECT().AddMessage(gomock.Any(), userID, threadID, domain.AgentRoleAssistant, "It failed.").Return(nil)

	require.NoError(t, svc.Reply(context.Background(), userID, threadID, "It failed."))
}

func TestList(t *testing.T) {
	t.Run("returns the page and the total of the user", func(t *testing.T) {
		userID := uuid.New()
		page := []domain.AgentThread{{ThreadID: uuid.New(), Title: "first"}}
		svc, repo := newService(t)
		repo.EXPECT().List(gomock.Any(), userID, 10, 5).Return(page, nil)
		repo.EXPECT().Count(gomock.Any(), userID).Return(12, nil)

		got, err := svc.List(context.Background(), userID, agentthreads.ListQuery{Offset: 10, Limit: 5})

		require.NoError(t, err)
		assert.Equal(t, page, got.Entries)
		assert.Equal(t, 12, got.Total)
	})
}

func TestGet(t *testing.T) {
	userID, threadID := uuid.New(), uuid.New()

	t.Run("returns the session with its messages", func(t *testing.T) {
		svc, repo := newService(t)
		thread := domain.AgentThread{ThreadID: threadID, Title: "first"}
		messages := []domain.AgentMessage{{Role: domain.AgentRoleUser, Content: "hi"}}
		repo.EXPECT().Get(gomock.Any(), userID, threadID).Return(thread, nil)
		repo.EXPECT().Messages(gomock.Any(), userID, threadID).Return(messages, nil)

		got, err := svc.Get(context.Background(), userID, threadID)

		require.NoError(t, err)
		assert.Equal(t, thread, got.AgentThread)
		assert.Equal(t, messages, got.Messages)
	})

	t.Run("returns not found for a session that the user does not have", func(t *testing.T) {
		svc, repo := newService(t)
		repo.EXPECT().Get(gomock.Any(), userID, threadID).Return(domain.AgentThread{}, agentthreads.ErrThreadNotFound)

		_, err := svc.Get(context.Background(), userID, threadID)

		assert.ErrorIs(t, err, agentthreads.ErrThreadNotFound)
	})
}

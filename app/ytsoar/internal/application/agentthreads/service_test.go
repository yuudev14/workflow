package agentthreads_test

import (
	"context"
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

func TestTouch(t *testing.T) {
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
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockThreadRepository(gomock.NewController(t))
			repo.EXPECT().Upsert(gomock.Any(), userID, threadID, tc.title).Return(nil)

			require.NoError(t, agentthreads.NewService(repo).Touch(context.Background(), userID, threadID, tc.message))
		})
	}
}

func TestList(t *testing.T) {
	t.Run("returns the page and the total of the user", func(t *testing.T) {
		userID := uuid.New()
		page := []domain.AgentThread{{ThreadID: uuid.New(), Title: "first"}}
		repo := mocks.NewMockThreadRepository(gomock.NewController(t))
		repo.EXPECT().List(gomock.Any(), userID, 10, 5).Return(page, nil)
		repo.EXPECT().Count(gomock.Any(), userID).Return(12, nil)

		got, err := agentthreads.NewService(repo).List(context.Background(), userID, agentthreads.ListQuery{Offset: 10, Limit: 5})

		require.NoError(t, err)
		assert.Equal(t, page, got.Entries)
		assert.Equal(t, 12, got.Total)
	})
}

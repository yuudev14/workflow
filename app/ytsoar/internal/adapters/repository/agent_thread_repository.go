package repository

import (
	"context"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yuudev14/ytsoar/db"
	"github.com/yuudev14/ytsoar/internal/application/agentthreads"
	"github.com/yuudev14/ytsoar/internal/domain"
	"github.com/yuudev14/ytsoar/internal/logger"
)

type AgentThreadRepositoryImpl struct {
	logger logger.Logger
	q      QuerierTx
	pool   *pgxpool.Pool
}

func NewAgentThreadRepositoryImpl(log logger.Logger, q QuerierTx, pool *pgxpool.Pool) *AgentThreadRepositoryImpl {
	return &AgentThreadRepositoryImpl{logger: log, q: q, pool: pool}
}

func (r *AgentThreadRepositoryImpl) queriesFromContext(ctx context.Context) db.Querier {
	if tx, ok := txFromContext(ctx); ok {
		return r.q.WithTx(tx)
	}
	return r.q
}

func (r *AgentThreadRepositoryImpl) Upsert(ctx context.Context, userID, threadID uuid.UUID, title string) error {
	return r.queriesFromContext(ctx).UpsertAgentThread(ctx, db.UpsertAgentThreadParams{
		UserID:   toPgUUID(userID),
		ThreadID: toPgUUID(threadID),
		Title:    title,
	})
}

func (r *AgentThreadRepositoryImpl) AddMessage(ctx context.Context, userID, threadID uuid.UUID, role, content string) error {
	return r.queriesFromContext(ctx).AddAgentMessage(ctx, db.AddAgentMessageParams{
		UserID:   toPgUUID(userID),
		ThreadID: toPgUUID(threadID),
		Role:     role,
		Content:  content,
	})
}

func (r *AgentThreadRepositoryImpl) Messages(ctx context.Context, userID, threadID uuid.UUID) ([]domain.AgentMessage, error) {
	rows, err := r.queriesFromContext(ctx).ListAgentMessages(ctx, db.ListAgentMessagesParams{
		UserID:   toPgUUID(userID),
		ThreadID: toPgUUID(threadID),
	})
	if err != nil {
		return nil, err
	}
	messages := make([]domain.AgentMessage, len(rows))
	for i, row := range rows {
		messages[i] = domain.AgentMessage{Role: row.Role, Content: row.Content, CreatedAt: row.CreatedAt.Time}
	}
	return messages, nil
}

func (r *AgentThreadRepositoryImpl) Get(ctx context.Context, userID, threadID uuid.UUID) (domain.AgentThread, error) {
	row, err := r.queriesFromContext(ctx).GetAgentThread(ctx, db.GetAgentThreadParams{
		UserID:   toPgUUID(userID),
		ThreadID: toPgUUID(threadID),
	})
	if err != nil {
		return domain.AgentThread{}, mapNoRows(err, agentthreads.ErrThreadNotFound)
	}
	return domain.AgentThread{
		ThreadID:  fromPgUUID(row.ThreadID),
		Title:     row.Title,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

type agentThreadRow struct {
	ThreadID  uuid.UUID `db:"thread_id"`
	Title     string    `db:"title"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

func (r *AgentThreadRepositoryImpl) List(ctx context.Context, userID uuid.UUID, offset, limit int) ([]domain.AgentThread, error) {
	stmt := sq.Select("thread_id", "title", "created_at", "updated_at").
		From("agent_threads").
		Where(sq.Eq{"user_id": userID}).
		OrderBy("updated_at DESC", "thread_id").
		Offset(uint64(offset)).
		Limit(uint64(limit)).
		PlaceholderFormat(sq.Dollar)

	rows, err := CollectRowsFromSqlizer[agentThreadRow](ctx, stmt, r.pool, r.logger)
	if err != nil {
		return nil, err
	}
	list := make([]domain.AgentThread, len(rows))
	for i, row := range rows {
		list[i] = domain.AgentThread{
			ThreadID:  row.ThreadID,
			Title:     row.Title,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		}
	}
	return list, nil
}

func (r *AgentThreadRepositoryImpl) Count(ctx context.Context, userID uuid.UUID) (int, error) {
	stmt := sq.Select("count(*)").
		From("agent_threads").
		Where(sq.Eq{"user_id": userID}).
		PlaceholderFormat(sq.Dollar)
	return CollectOneScalarFromSqlizer[int](ctx, stmt, r.pool, r.logger)
}

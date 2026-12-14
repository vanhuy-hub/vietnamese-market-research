package repositories

import (
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ChatRepository maps generated query results to the chat domain.
type ChatRepository struct {
	querier dbgen.Querier
	pool *pgxpool.Pool
}

func NewChatRepository(pool *pgxpool.Pool) *ChatRepository {
	return &ChatRepository{querier: dbgen.New(pool), pool:pool}
}

func (repo *ChatRepository) ListConversations(
	ctx context.Context,
	userID uuid.UUID,
	limit, offset int,
) ([]domains.ChatConversation, error) {
	rows, err := repo.querier.ListChatConversations(ctx, dbgen.ListChatConversationsParams{
		UserID:     pgUUID(userID),
		PageOffset: int32(offset),
		PageSize:   int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("query chat conversations: %w", err)
	}

	items := make([]domains.ChatConversation, 0, len(rows))
	for _, row := range rows {
		items = append(items, domains.ChatConversation{
			ID:        row.ID,
			Title:     row.Title,
			UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return items, nil
}

func (repo *ChatRepository) ListMessages(
	ctx context.Context,
	userID, conversationID uuid.UUID,
	beforeID *int64,
	limit int,
) (domains.ChatConversation, []domains.ChatMessage, error) {
	owner := pgUUID(userID)
	conversationKey := pgUUID(conversationID)

	// Check ownership separately so an owned conversation with no messages is not a 404.
	row, err := repo.querier.GetOwnedChatConversation(ctx, dbgen.GetOwnedChatConversationParams{
		ConversationID: conversationKey,
		UserID:         owner,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.ChatConversation{}, nil, domains.ErrChatConversationNotFound
	}
	if err != nil {
		return domains.ChatConversation{}, nil, fmt.Errorf("query owned chat conversation: %w", err)
	}

	// Keep the owner filter in the message query as well.
	rows, err := repo.querier.ListOwnedChatMessages(ctx, dbgen.ListOwnedChatMessagesParams{
		ConversationID: conversationKey,
		UserID:         owner,
		BeforeID:       beforeID,
		PageSize:       int32(limit),
	})
	if err != nil {
		return domains.ChatConversation{}, nil, fmt.Errorf("query chat messages: %w", err)
	}

	conversation := domains.ChatConversation{
		ID:        row.ID,
		Title:     row.Title,
		UpdatedAt: row.UpdatedAt.Time,
	}
	items := make([]domains.ChatMessage, 0, len(rows))
	for _, row := range rows {
		items = append(items, domains.ChatMessage{
			ID:        row.ID,
			Role:      row.Role,
			Content:   row.Content,
			Citations: row.Citations,
			CreatedAt: row.CreatedAt.Time,
		})
	}
	return conversation, items, nil
}

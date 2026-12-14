package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
)

type ChatHistoryRepository interface {
	ListConversations(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domains.ChatConversation, error)
	ListMessages(ctx context.Context, userID, conversationID uuid.UUID, beforeID *int64, limit int) (domains.ChatConversation, []domains.ChatMessage, error)
}

type ChatService struct {
	repository ChatHistoryRepository
	writer ChatConversationWriter
	answerer ConversationAnswerer
}

func NewChatService(repository ChatHistoryRepository) *ChatService {
	return &ChatService{repository: repository}
}

const maxChatPageSize = 100

func (service *ChatService) ListConversations(ctx context.Context, userID uuid.UUID, limit, offset int) (domains.ChatConversationPage, error) {
	if limit < 1 || limit > maxChatPageSize || offset < 0 || offset > 100_000 {
		return domains.ChatConversationPage{}, utils.NewAppError(
			"VALIDATION_ERROR", "limit phải từ 1 đến 100 và offset phải từ 0 đến 100000", http.StatusBadRequest, nil,
		)
	}

	items, err := service.repository.ListConversations(ctx, userID, limit+1, offset)
	if err != nil {
		return domains.ChatConversationPage{}, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return domains.ChatConversationPage{Items: items, HasMore: hasMore}, nil
}

func (service *ChatService) ListMessages(ctx context.Context, userID, conversationID uuid.UUID, beforeID *int64, limit int) (domains.ChatMessagePage, error) {
	if limit < 1 || limit > maxChatPageSize || (beforeID != nil && *beforeID <= 0) {
		return domains.ChatMessagePage{}, utils.NewAppError(
			"VALIDATION_ERROR", "limit phải từ 1 đến 100 và before_id phải là số dương", http.StatusBadRequest, nil,
		)
	}

	conversation, items, err := service.repository.ListMessages(ctx, userID, conversationID, beforeID, limit+1)
	if errors.Is(err, domains.ErrChatConversationNotFound) {
		return domains.ChatMessagePage{}, utils.NewAppError(
			"CHAT_CONVERSATION_NOT_FOUND", "Không tìm thấy cuộc trò chuyện", http.StatusNotFound, nil,
		)
	}
	if err != nil {
		return domains.ChatMessagePage{}, err
	}
	page := domains.ChatMessagePage{Conversation: conversation, HasMore: len(items) > limit}
	if page.HasMore {
		items = items[:limit]
		page.NextBeforeID = items[len(items)-1].ID
	}
	slices.Reverse(items)
	page.Items = items
	return page, nil
}

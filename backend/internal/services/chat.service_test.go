package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type chatHistoryStub struct {
	messageIDs []int64
	err        error
}

func (stub chatHistoryStub) ListConversations(context.Context, uuid.UUID, int, int) ([]domains.ChatConversation, error) {
	return nil, stub.err
}

func (stub chatHistoryStub) ListMessages(_ context.Context, _, conversationID uuid.UUID, _ *int64, limit int) (domains.ChatConversation, []domains.ChatMessage, error) {
	items := make([]domains.ChatMessage, 0, len(stub.messageIDs))
	for _, id := range stub.messageIDs[:min(limit, len(stub.messageIDs))] {
		items = append(items, domains.ChatMessage{ID: id})
	}
	return domains.ChatConversation{ID: conversationID.String()}, items, stub.err
}

func TestChatMessagePageUsesOldestReturnedIDAsCursor(t *testing.T) {
	service := NewChatService(chatHistoryStub{messageIDs: []int64{9, 8, 7}})
	page, err := service.ListMessages(context.Background(), uuid.New(), uuid.New(), nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !page.HasMore || page.NextBeforeID != 8 || len(page.Items) != 2 ||
		page.Items[0].ID != 8 || page.Items[1].ID != 9 {
		t.Fatalf("unexpected page: %+v", page)
	}
}

func TestChatMessagePageMapsMissingOwnedConversationTo404(t *testing.T) {
	service := NewChatService(chatHistoryStub{err: domains.ErrChatConversationNotFound})
	_, err := service.ListMessages(context.Background(), uuid.New(), uuid.New(), nil, 30)
	var appError *utils.AppError
	if !errors.As(err, &appError) || appError.StatusCode() != http.StatusNotFound {
		t.Fatalf("expected 404, got %v", err)
	}
}

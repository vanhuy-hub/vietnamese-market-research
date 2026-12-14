package domains

import (
	"encoding/json"
	"errors"
	"time"
)

var ErrChatConversationNotFound = errors.New("chat conversation not found")

type ChatConversation struct {
	ID        string
	Title     string
	UpdatedAt time.Time
}

type ChatMessage struct {
	ID        int64
	Role      string
	Content   string
	Citations json.RawMessage
	CreatedAt time.Time
}

type ChatConversationPage struct {
	Items   []ChatConversation
	HasMore bool
}

type ChatMessagePage struct {
	Conversation ChatConversation
	Items        []ChatMessage
	HasMore      bool
	NextBeforeID int64
}

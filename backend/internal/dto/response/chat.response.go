package response

import (
	"encoding/json"
	"time"
)

type ChatConversationItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ChatConversationList struct {
	Items   []ChatConversationItem `json:"items"`
	HasMore bool                   `json:"has_more"`
}

type ChatMessageItem struct {
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Citations json.RawMessage `json:"citations"`
	CreatedAt time.Time       `json:"created_at"`
}

type ChatMessageList struct {
	Conversation ChatConversationItem `json:"conversation"`
	Items        []ChatMessageItem    `json:"items"`
	HasMore      bool                 `json:"has_more"`
	NextBeforeID string               `json:"next_before_id,omitempty"`
}

package domains

import (
	"encoding/json"
	"errors"
)

var (
	ErrChatTurnConflict = errors.New("chat conversation changed while answering")
	ErrChatClientIDConflict = errors.New("client message ID already used for different content")
)
type ChatTurnData struct {
	UserMessageID int64
	AssistantMessageID int64
	Content string
	Result json.RawMessage
}

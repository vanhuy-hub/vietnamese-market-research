// Endpoint khách: chỉ tra cứu dữ liệu qua engine hiện tại, không tạo hội thoại trong DB.
// State có chữ ký HMAC để client không thể giả mạo ID hoặc ngữ cảnh đã xác minh.
package handlers

import (
    "crypto/hmac"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "net/http"

    "app/internal/assistant"
    "app/internal/services"
    "app/internal/utils"

    "github.com/gin-gonic/gin"
)

type GuestAssistantHandler struct {
    legacy *assistant.Service
    answerer services.ConversationAnswerer
    secret []byte
}

func NewGuestAssistantHandler(legacy *assistant.Service, answerer services.ConversationAnswerer, secret string) *GuestAssistantHandler {
    return &GuestAssistantHandler{legacy: legacy, answerer: answerer, secret: []byte(secret)}
}

func (h *GuestAssistantHandler) signature(state assistant.ConversationState) string {
    state.GuestSignature = ""
    payload, err := json.Marshal(state)
    if err != nil { return "" }
    mac := hmac.New(sha256.New, h.secret)
    mac.Write([]byte("market-atlas/guest-chat/v1:"))
    mac.Write(payload)
    return hex.EncodeToString(mac.Sum(nil))
}

func (h *GuestAssistantHandler) trustedState(state assistant.ConversationState) assistant.ConversationState {
    expected := h.signature(state)
    if expected == "" || !hmac.Equal([]byte(state.GuestSignature), []byte(expected)) {
        return assistant.ConversationState{}
    }
    state.GuestSignature = ""
    return state
}

func (h *GuestAssistantHandler) Answer(ctx *gin.Context) {
    ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 64<<10)
    var req struct {
        Question string `json:"question" binding:"required,max=2000"`
        BoundaryCode string `json:"boundary_code" binding:"omitempty,max=100"`
        TemporalScope *assistant.TemporalScope `json:"temporal_scope"`
        KeywordOnly bool `json:"keyword_only"`
        State assistant.ConversationState `json:"conversation_state"`
    }
    if err := ctx.ShouldBindJSON(&req); err != nil {
        _ = ctx.Error(utils.NewAppError("VALIDATION_ERROR", "Dữ liệu câu hỏi không hợp lệ hoặc quá dài", http.StatusBadRequest, nil))
        ctx.Abort()
        return
    }

    input := assistant.Request{Question: req.Question, BoundaryCode: req.BoundaryCode, TemporalScope: req.TemporalScope, KeywordOnly: req.KeywordOnly}
    engine := h.answerer
    scope := req.TemporalScope
    if scope != nil && input.BoundaryCode == "" { input.BoundaryCode = scope.BoundaryCode }
    // MCP hiện chưa xử lý được snapshot/ngày địa giới cụ thể; giữ nhánh cũ cho trường hợp này.
    if input.KeywordOnly || (scope != nil && (scope.BoundaryAsOf != "" || scope.DataAsOf != "" || scope.SnapshotID != 0)) {
        engine = h.legacy
    }
    out, next, err := engine.AnswerTurn(ctx.Request.Context(), input, h.trustedState(req.State))
    if err == nil {
        next.GuestSignature = h.signature(next)
    }
    writeAssistantResult(ctx, out, next, err)
}

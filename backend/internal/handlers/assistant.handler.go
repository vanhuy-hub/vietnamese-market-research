package handlers

import (
	"context"
	"errors"
	"net/http"

	"app/internal/assistant"
	"app/internal/dto/response"
	"app/internal/services"
	"app/internal/utils"

	"github.com/gin-gonic/gin"
)

type AssistantHandler struct {
	service *assistant.Service
	general services.ConversationAnswerer
}

func NewAssistantHandler(service *assistant.Service) *AssistantHandler {
	return &AssistantHandler{service: service}
}

// SetGeneralAnswerer is only used during startup by the opt-in development route.
func (h *AssistantHandler) SetGeneralAnswerer(answerer services.ConversationAnswerer) {
	h.general = answerer
}

func (h *AssistantHandler) Answer(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 16<<10)
	var req struct {
		assistant.Request
		ConversationState assistant.ConversationState `json:"conversation_state"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			_ = ctx.Error(utils.NewAppError("BODY_TOO_LARGE", "Nội dung vượt giới hạn 16 KiB", http.StatusRequestEntityTooLarge, nil))
		} else {
			_ = ctx.Error(utils.NewAppError("VALIDATION_ERROR", "Dữ liệu câu hỏi không hợp lệ", http.StatusBadRequest, nil))
		}
		ctx.Abort()
		return
	}

	var answerer services.ConversationAnswerer = h.service
	scope := req.TemporalScope
	if h.general != nil && req.DocumentKey == "" && req.DocumentMode == "" &&
		(req.Intent == "" || req.Intent == "auto") && req.AreaName == "" &&
		req.IndicatorCode == "" && req.Year == 0 && req.AsOf == "" && !req.KeywordOnly &&
		(scope == nil || (scope.BoundaryAsOf == "" && scope.DataAsOf == "" && scope.SnapshotID == 0)) {
		answerer = h.general
		if req.BoundaryCode == "" && scope != nil { req.BoundaryCode = scope.BoundaryCode }
		// Guest state is a context hint; do not echo other client-supplied state into the MCP path.
		guest := req.ConversationState.MCP
		req.ConversationState = assistant.ConversationState{}
		if guest != nil {
			req.ConversationState.MCP = &assistant.MCPContext{PriorQuestions:guest.PriorQuestions, Pending:guest.Pending}
		}
	}
	out, next, err := answerer.AnswerTurn(ctx.Request.Context(), req.Request, req.ConversationState)
	writeAssistantResult(ctx, out, next, err)
}

func writeAssistantResult(ctx *gin.Context, out assistant.Result, next assistant.ConversationState, err error) {
	if err != nil {
		var known *utils.AppError
		switch {
		case errors.Is(err, context.Canceled) && ctx.Request.Context().Err() != nil:
			return
		case errors.Is(err, context.DeadlineExceeded):
			_ = ctx.Error(utils.NewAppError("ASSISTANT_TIMEOUT", "Hết thời gian tra cứu", http.StatusGatewayTimeout, nil))
		case errors.As(err, &known) && known.StatusCode() >= 400 && (known.StatusCode() < 500 || known.StatusCode() == http.StatusServiceUnavailable || known.StatusCode() == http.StatusGatewayTimeout):
			_ = ctx.Error(known)
		default:
			_ = ctx.Error(utils.NewAppError("ASSISTANT_FAILED", "Không thể hoàn tất tra cứu", http.StatusInternalServerError, nil))
		}
		ctx.Abort()
		return
	}
	out.ConversationState = &next
	ctx.JSON(http.StatusOK, response.Success(out))
}

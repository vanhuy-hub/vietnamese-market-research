package handlers

import (
	"context"
	"errors"
	"net/http"

	"app/internal/assistant"
	"app/internal/dto/response"
	"app/internal/utils"

	"github.com/gin-gonic/gin"
)

type AssistantHandler struct {
	service *assistant.Service
}

func NewAssistantHandler(service *assistant.Service) *AssistantHandler {
	return &AssistantHandler{service: service}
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

	out, next, err := h.service.AnswerTurn(ctx.Request.Context(), req.Request,req.ConversationState)
	if err != nil {
		var known *utils.AppError
		switch {
		case errors.Is(err, context.Canceled) && ctx.Request.Context().Err() != nil:
			return
		case errors.Is(err, context.DeadlineExceeded):
			_ = ctx.Error(utils.NewAppError("ASSISTANT_TIMEOUT", "Hết thời gian tra cứu", http.StatusGatewayTimeout, nil))
		case errors.As(err, &known) && known.StatusCode() >= 400 && known.StatusCode() < 500:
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

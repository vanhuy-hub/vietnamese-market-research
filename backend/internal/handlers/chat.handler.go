package handlers

import (
	"app/internal/domains"
	"app/internal/dto/response"
	"app/internal/middlewares"
	"app/internal/services"
	"app/internal/utils"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ChatHandler struct {
	service *services.ChatService
}

func NewChatHandler(service *services.ChatService) *ChatHandler {
	return &ChatHandler{service: service}
}

func (handler *ChatHandler) ListConversations(ctx *gin.Context) {
	userID, ok := middlewares.AccessUserID(ctx)
	if !ok {
		abortChatError(ctx, utils.NewAppError("UNAUTHORIZED", "Cần đăng nhập", http.StatusUnauthorized, nil))
		return
	}
	limit, err := strconv.Atoi(ctx.DefaultQuery("limit", "20"))
	if err != nil {
		abortChatInput(ctx, "limit")
		return
	}
	offset, err := strconv.Atoi(ctx.DefaultQuery("offset", "0"))
	if err != nil {
		abortChatInput(ctx, "offset")
		return
	}

	page, err := handler.service.ListConversations(ctx.Request.Context(), userID, limit, offset)
	if err != nil {
		abortChatError(ctx, err)
		return
	}
	items := make([]response.ChatConversationItem, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, chatConversationResponse(item))
	}
	ctx.JSON(http.StatusOK, response.Success(response.ChatConversationList{Items: items, HasMore: page.HasMore}))
}

func (handler *ChatHandler) ListMessages(ctx *gin.Context) {
	userID, ok := middlewares.AccessUserID(ctx)
	if !ok {
		abortChatError(ctx, utils.NewAppError("UNAUTHORIZED", "Cần đăng nhập", http.StatusUnauthorized, nil))
		return
	}
	conversationID, err := uuid.Parse(ctx.Param("conversationID"))
	if err != nil || conversationID == uuid.Nil {
		abortChatInput(ctx, "conversation_id")
		return
	}
	limit, err := strconv.Atoi(ctx.DefaultQuery("limit", "30"))
	if err != nil {
		abortChatInput(ctx, "limit")
		return
	}
	var beforeID *int64
	if raw, present := ctx.GetQuery("before_id"); present {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			abortChatInput(ctx, "before_id")
			return
		}
		beforeID = &parsed
	}

	page, err := handler.service.ListMessages(ctx.Request.Context(), userID, conversationID, beforeID, limit)
	if err != nil {
		abortChatError(ctx, err)
		return
	}
	items := make([]response.ChatMessageItem, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, response.ChatMessageItem{
			ID: strconv.FormatInt(item.ID, 10), Role: item.Role, Content: item.Content,
			Citations: item.Citations, CreatedAt: item.CreatedAt.UTC(),
		})
	}
	result := response.ChatMessageList{
		Conversation: chatConversationResponse(page.Conversation),
		Items: items, HasMore: page.HasMore,
	}
	if page.HasMore {
		result.NextBeforeID = strconv.FormatInt(page.NextBeforeID, 10)
	}
	ctx.JSON(http.StatusOK, response.Success(result))
}

func chatConversationResponse(item domains.ChatConversation) response.ChatConversationItem {
	return response.ChatConversationItem{ID: item.ID, Title: item.Title, UpdatedAt: item.UpdatedAt.UTC()}
}

func abortChatInput(ctx *gin.Context, field string) {
	abortChatError(ctx, utils.NewAppError("VALIDATION_ERROR", "Tham số không hợp lệ", http.StatusBadRequest, map[string]string{"field": field}))
}

func abortChatError(ctx *gin.Context, err error) {
	_ = ctx.Error(err)
	ctx.Abort()
}

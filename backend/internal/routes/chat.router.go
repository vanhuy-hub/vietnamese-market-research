package routes

import (
	"app/internal/handlers"
	"app/internal/utils"
	"net/http"
	"time"
	"golang.org/x/time/rate"

	"github.com/gin-gonic/gin"
)

type ChatRouter struct {
	handler *handlers.ChatHandler
	authenticate gin.HandlerFunc
	sendLimiter *rate.Limiter
}

func NewChatRouter(handler *handlers.ChatHandler, authenticate gin.HandlerFunc) Router {
	return &ChatRouter{handler: handler, authenticate: authenticate, sendLimiter:rate.NewLimiter(rate.Every(time.Second),6)}
}

func (router *ChatRouter) Register(apiV1 *gin.RouterGroup) {
	chat := apiV1.Group("/chat", protectChatResponse, router.authenticate)
	chat.GET("/conversations", router.handler.ListConversations)
	chat.POST("/conversations", router.limitSend, router.handler.CreateConversation)
	chat.POST("/conversations/:conversationID/messages", router.limitSend, router.handler.SendMessage)
	chat.GET("/conversations/:conversationID/messages", router.handler.ListMessages)
}

func (router *ChatRouter) limitSend(ctx *gin.Context) {
	if !router.sendLimiter.Allow() {
		_ = ctx.Error(utils.NewAppError("CHAT_RATE_LIMIT","Bạn thử lại sau vài giây nhé.",http.StatusTooManyRequests,nil))
		ctx.Abort()
		return
	}
	ctx.Next()
}

func protectChatResponse(ctx *gin.Context) {
	ctx.Header("Cache-Control", "private, no-store")
	if logger, ok := ctx.Writer.(*utils.HttpResponseLogger); ok {
		logger.OmitBody()
	}
	ctx.Next()
}

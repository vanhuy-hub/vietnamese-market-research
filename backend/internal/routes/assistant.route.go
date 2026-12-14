package routes

import (
	"net/http"
	"time"

	"app/internal/handlers"
	"app/internal/utils"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type AssistantRouter struct {
	handler *handlers.AssistantHandler
	limiter *rate.Limiter
}

func NewAssistantRouter(handler *handlers.AssistantHandler) Router {
	return &AssistantRouter{
		handler: handler,
		limiter: rate.NewLimiter(rate.Every(5*time.Second), 3),
	}
}

func (r *AssistantRouter) Register(apiV1 *gin.RouterGroup) {
	apiV1.POST("/assistant/messages", protectChatResponse, r.limit, r.handler.Answer)
}

func (r *AssistantRouter) limit(ctx *gin.Context) {
	if !r.limiter.Allow() {
		_ = ctx.Error(utils.NewAppError("ASSISTANT_RATE_LIMIT", "Vui lòng thử lại sau vài giây", http.StatusTooManyRequests, nil))
		ctx.Abort()
		return
	}
	ctx.Next()
}

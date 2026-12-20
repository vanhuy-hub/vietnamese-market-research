// Route công khai riêng cho khách; không bỏ middleware xác thực của chat tài khoản.
package routes

import (
    "net/http"
    "time"

    "app/internal/handlers"
    "app/internal/utils"

    "github.com/gin-gonic/gin"
    "golang.org/x/time/rate"
)

type GuestAssistantRouter struct {
    handler *handlers.GuestAssistantHandler
    limiter *rate.Limiter
    slots chan struct{}
}

func NewGuestAssistantRouter(handler *handlers.GuestAssistantHandler) Router {
    return &GuestAssistantRouter{handler: handler, limiter: rate.NewLimiter(rate.Every(5*time.Second), 3), slots: make(chan struct{}, 2)}
}

func (r *GuestAssistantRouter) Register(apiV1 *gin.RouterGroup) {
    apiV1.POST("/assistant/guest/messages", protectChatResponse, r.limit, r.handler.Answer)
}

func (r *GuestAssistantRouter) limit(ctx *gin.Context) {
    if r.limiter.Allow() {
        select {
        case r.slots <- struct{}{}:
            defer func() { <-r.slots }()
            ctx.Next()
            return
        default:
        }
    }
    _ = ctx.Error(utils.NewAppError("ASSISTANT_RATE_LIMIT", "Có nhiều lượt tra cứu, vui lòng thử lại sau.", http.StatusTooManyRequests, nil))
    ctx.Abort()
}

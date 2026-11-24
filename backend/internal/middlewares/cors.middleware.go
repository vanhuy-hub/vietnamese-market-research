package middlewares

import (
	"app/internal/dto/response"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type CorsMiddleware struct {
	allowedOrigins map[string]struct{}
}

func NewCorsMiddleware(origins []string) *CorsMiddleware {
	allowedOrigins := make(map[string]struct{}, len(origins))

	for _, origin := range origins {
		normalized := strings.TrimSpace(origin)
		if normalized != "" {
			allowedOrigins[normalized] = struct{}{}
		}
	}

	return &CorsMiddleware{allowedOrigins: allowedOrigins}
}

func (mid *CorsMiddleware) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		origin := strings.TrimSpace(ctx.GetHeader("Origin"))

		if origin != "" {
			if _, allowed := mid.allowedOrigins[origin]; !allowed {
				ctx.AbortWithStatusJSON(
					http.StatusForbidden,
					response.ErrorResponse{
						Error: response.ErrorBody{
							Code:      "CORS_ORIGIN_DENIED",
							Message:   "Origin is not allowed",
							RequestID: ctx.GetString("request_id"),
						},
					},
				)
				return
			}

			ctx.Header("Access-Control-Allow-Origin", origin)
			ctx.Header("Vary", "Origin")
			ctx.Header("Access-Control-Allow-Credentials", "true")
			ctx.Header(
				"Access-Control-Allow-Methods",
				"GET, POST, PUT, PATCH, DELETE, OPTIONS",
			)
			ctx.Header(
				"Access-Control-Allow-Headers",
				"Content-Type, Authorization, X-Request-Id, Idempotency-Key",
			)
			ctx.Header(
				"Access-Control-Expose-Headers",
				"X-Request-Id, Retry-After",
			)
		}

		if ctx.Request.Method == http.MethodOptions {
			ctx.AbortWithStatus(http.StatusNoContent)
			return
		}

		ctx.Next()
	}
}

package middlewares

import (
	"app/internal/dto/response"
	"fmt"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

type RecoveryMiddleware struct {
	logger zerolog.Logger
}

func NewRecoveryMiddleware(appLogger zerolog.Logger) *RecoveryMiddleware {
	return &RecoveryMiddleware{
		logger: appLogger.With().
			Str("component", "panic_recovery").
			Logger(),
	}
}

func (mid *RecoveryMiddleware) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			requestID := ctx.GetString("request_id")

			mid.logger.Error().
				Str("request_id", requestID).
				Str("method", ctx.Request.Method).
				Str("path", ctx.Request.URL.Path).
				Str("panic", fmt.Sprint(recovered)).
				Bytes("stack", debug.Stack()).
				Msg("panic recovered")

			ctx.Abort()

			if ctx.Writer.Written() {
				return
			}

			ctx.AbortWithStatusJSON(
				http.StatusInternalServerError,
				response.ErrorResponse{
					Error: response.ErrorBody{
						Code:      "INTERNAL_ERROR",
						Message:   "Internal server error",
						RequestID: requestID,
					},
				},
			)
		}()

		ctx.Next()
	}
}

package middlewares

import (
	"app/internal/dto/response"
	"app/internal/utils"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

type ErrorHandlerMiddleware struct {
	logger zerolog.Logger
}

func NewErrorHandlerMiddleware(
	appLogger zerolog.Logger,
) *ErrorHandlerMiddleware {
	return &ErrorHandlerMiddleware{
		logger: appLogger.With().
			Str("component", "error_handler").
			Logger(),
	}
}

func (mid *ErrorHandlerMiddleware) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Next()

		if len(ctx.Errors) == 0 || ctx.Writer.Written() {
			return
		}

		err := ctx.Errors.Last().Err
		requestID := ctx.GetString("request_id")

		var appError *utils.AppError
		if errors.As(err, &appError) {
			setRetryAfterHeader(ctx, appError)
			ctx.AbortWithStatusJSON(
				appError.StatusCode(),
				response.ErrorResponse{
					Error: response.ErrorBody{
						Code:      appError.Code,
						Message:   appError.Message,
						Details:   appError.Details,
						RequestID: requestID,
					},
				},
			)
			return
		}

		mid.logger.Error().
			Err(err).
			Str("request_id", requestID).
			Str("method", ctx.Request.Method).
			Str("path", ctx.Request.URL.Path).
			Msg("unhandled request error")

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
	}
}

func setRetryAfterHeader(
	ctx *gin.Context,
	appError *utils.AppError,
) {
	if appError.StatusCode() != http.StatusTooManyRequests {
		return
	}

	details, ok := appError.Details.(map[string]any)
	if !ok {
		return
	}

	retryAfter, ok := details["retry_after_seconds"].(int)
	if !ok || retryAfter <= 0 {
		return
	}

	ctx.Header("Retry-After", strconv.Itoa(retryAfter))
}

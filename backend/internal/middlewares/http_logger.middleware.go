package middlewares

import (
	"app/internal/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

type HttpLoggerMiddleware struct {
	logger zerolog.Logger
}

func NewHttpLoggerMiddleware(logger zerolog.Logger) Middleware {
	return &HttpLoggerMiddleware{logger: logger.With().Str("component", "http").Logger()}
}

func (mid *HttpLoggerMiddleware) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		startedAt := time.Now()

		requestData := utils.GetRequestData(ctx)

		loggerResponse := utils.NewHttpResponseLogger(
			ctx.Writer,
		)

		ctx.Writer = loggerResponse

		ctx.Next()

		statusCode := ctx.Writer.Status()

		logEvent := mid.logger.Info()
		if statusCode >= http.StatusInternalServerError {
			logEvent = mid.logger.Error()
		} else if statusCode >= http.StatusBadRequest {
			logEvent = mid.logger.Warn()
		}

		responseData := loggerResponse.ResponseData()

		logEvent.
			Str("request_id", ctx.GetString("request_id")).
			Str("client_ip", ctx.ClientIP()).
			Str("method", ctx.Request.Method).
			Str("path", ctx.Request.URL.Path).
			Str("query", ctx.Request.URL.RawQuery).
			Str("protocol", ctx.Request.Proto).
			Int("status_code", statusCode).
			Int64("latency_ms", time.Since(startedAt).Milliseconds()).
			Str("user_agent", ctx.Request.UserAgent()).
			Interface("request", requestData).
			Interface("response", responseData).
			Msg("http_request")
	}

}

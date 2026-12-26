package middlewares

import (
	"app/internal/utils"
	"net/http"
	"strings"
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
		// Search input may include a private address; avoid logging query strings,
		// reference tokens, or response payloads from the provider.
		if strings.HasPrefix(ctx.Request.URL.Path, "/api/v1/map-search/") {
			ctx.Next()
			statusCode := ctx.Writer.Status()
			event := mid.logger.Info()
			if statusCode >= http.StatusInternalServerError {
				event = mid.logger.Error()
			} else if statusCode >= http.StatusBadRequest {
				event = mid.logger.Warn()
			}
			event.Str("request_id", ctx.GetString("request_id")).
				Str("method", ctx.Request.Method).
				Str("path", ctx.Request.URL.Path).
				Int("status_code", statusCode).
				Int64("latency_ms", time.Since(startedAt).Milliseconds()).
				Msg("map_search_request")
			return
		}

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

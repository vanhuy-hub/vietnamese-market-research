package middlewares

import (
	"app/internal/utils"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const requestIDHeader = "X-Request-Id"

type RequestIDMiddleware struct{}

func NewRequestIDMiddleware() *RequestIDMiddleware {
	return &RequestIDMiddleware{}
}

func (mid *RequestIDMiddleware) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		requestID := strings.TrimSpace(ctx.GetHeader(requestIDHeader))
		if !isValidRequestID(requestID) {
			requestID = uuid.NewString()
		}

		ctx.Set("request_id", requestID)
		ctx.Header(requestIDHeader, requestID)

		requestContext := utils.ContextWithRequestID(
			ctx.Request.Context(),
			requestID,
		)
		ctx.Request = ctx.Request.WithContext(requestContext)

		ctx.Next()
	}
}

func isValidRequestID(value string) bool {
	if len(value) < 8 || len(value) > 128 {
		return false
	}

	for _, character := range value {
		switch {
		case character >= 'a' && character <= 'z':
		case character >= 'A' && character <= 'Z':
		case character >= '0' && character <= '9':
		case character == '-', character == '_', character == '.', character == ':':
		default:
			return false
		}
	}

	return true
}

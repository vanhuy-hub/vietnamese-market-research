package middlewares

import (
	"app/internal/security"
	"app/internal/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const accessUserIDKey = "authenticated_user_id"

func RequireAccessToken(manager *security.TokenManager) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		headers := ctx.Request.Header.Values("Authorization")
		if len(headers) != 1 {
			rejectAccessToken(ctx)
			return
		}
		parts := strings.Fields(headers[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			rejectAccessToken(ctx)
			return
		}

		claims, err := manager.ParseAccessToken(parts[1])
		if err != nil {
			rejectAccessToken(ctx)
			return
		}
		userID, err := uuid.Parse(claims.Subject)
		if err != nil || userID == uuid.Nil {
			rejectAccessToken(ctx)
			return
		}
		ctx.Set(accessUserIDKey, userID)
		ctx.Next()
	}
}

func AccessUserID(ctx *gin.Context) (uuid.UUID, bool) {
	value, _ := ctx.Get(accessUserIDKey)
	userID, ok := value.(uuid.UUID)
	return userID, ok && userID != uuid.Nil
}

func rejectAccessToken(ctx *gin.Context) {
	ctx.Header("WWW-Authenticate", "Bearer")
	_ = ctx.Error(utils.NewAppError("UNAUTHORIZED", "Cần access token hợp lệ", http.StatusUnauthorized, nil))
	ctx.Abort()
}

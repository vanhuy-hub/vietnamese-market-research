package middlewares

import (
	"net/http"
	"net/url"
	"strings"

	"app/internal/security"
	"app/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// RequireChatSession preserves explicit Bearer semantics and accepts the
// existing login cookie only for this private chat scope. Browsers must send
// an exact configured Origin for any cookie-authenticated mutation.
func RequireChatSession(manager *security.TokenManager, origins []string) gin.HandlerFunc {
	bearer := RequireAccessToken(manager)
	trusted := make(map[string]bool,len(origins))
	for _, raw := range origins {
		origin:=strings.TrimSpace(raw)
		u,err:=url.Parse(origin)
		if err==nil && (u.Scheme=="https" || u.Scheme=="http") && u.Host!="" &&
			u.User==nil && u.Path=="" && u.RawQuery=="" && u.Fragment=="" {
			trusted[origin]=true
		}
	}
	return func(c *gin.Context) {
		if len(c.Request.Header.Values("Authorization"))>0 {
			bearer(c)
			return
		}
		origin:=strings.TrimSpace(c.GetHeader("Origin"))
		read:=c.Request.Method==http.MethodGet || c.Request.Method==http.MethodHead
		if (origin!="" && !trusted[origin]) || (!read && (len(c.Request.Header.Values("Origin"))!=1 || !trusted[origin])) {
			_ = c.Error(utils.NewAppError("CHAT_ORIGIN_DENIED","Nguồn truy cập chat không được phép.",http.StatusForbidden,nil))
			c.Abort()
			return
		}
		token,err:=c.Cookie("access_token")
		if err!=nil || strings.TrimSpace(token)=="" { rejectAccessToken(c);return }
		claims,err:=manager.ParseAccessToken(token)
		if err!=nil { rejectAccessToken(c);return }
		id,err:=uuid.Parse(claims.Subject)
		if err!=nil || id==uuid.Nil { rejectAccessToken(c);return }
		c.Set(accessUserIDKey,id)
		c.Next()
	}
}

package middlewares

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app/internal/security"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestChatSessionCookieRequiresTrustedOriginForWrites(t *testing.T) {
	manager,err:=security.NewTokenManager(strings.Repeat("a",32),strings.Repeat("b",32),"test","test",time.Minute)
	if err!=nil { t.Fatal(err) }
	id:=uuid.New()
	token,_,err:=manager.IssueAccessToken(id,"user",time.Now())
	if err!=nil { t.Fatal(err) }
	r:=gin.New()
	r.Use(RequireChatSession(manager,[]string{"http://localhost:5173","*"}))
	r.Any("/chat",func(c *gin.Context){
		if owner,ok:=AccessUserID(c);!ok || owner!=id { t.Error("incorrect owner") }
		c.Status(http.StatusNoContent)
	})
	for _,tc:=range []struct{method,origin,bearer string; cookie bool; want int}{
		{"GET","","",true,204},
		{"POST","http://localhost:5173","",true,204},
		{"POST","","",true,403},
		{"POST","https://example.invalid","",true,403},
		{"POST","*","",true,403},
		{"POST","","Bearer "+token,false,204},
		{"GET","","Bearer invalid",true,401},
		{"GET","","",false,401},
	} {
		q:=httptest.NewRequest(tc.method,"/chat",nil)
		if tc.cookie { q.AddCookie(&http.Cookie{Name:"access_token",Value:token}) }
		if tc.origin!="" { q.Header.Set("Origin",tc.origin) }
		if tc.bearer!="" { q.Header.Set("Authorization",tc.bearer) }
		rec:=httptest.NewRecorder();r.ServeHTTP(rec,q)
		// rejectAccessToken/Origin store AppError for the normal app error mapper.
		// No handler is reached in a reject case. Gin without that mapper has the default 200.
		if tc.want==204 && rec.Code!=204 || tc.want!=204 && rec.Code==204 {
			t.Errorf("%s %q: got %d, desired %d",tc.method,tc.origin,rec.Code,tc.want)
		}
	}
}

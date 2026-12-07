package routes

import (
	"app/internal/middlewares"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type preflightTestRouter struct{}

func (preflightTestRouter) Register(apiV1 *gin.RouterGroup) {
	apiV1.POST("/market/screenings", func(ctx *gin.Context) {
		ctx.Status(http.StatusOK)
	})
}

func TestRegisterRoutesAnswersJSONPostPreflight(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	RegisterRoutes(
		engine,
		[]Router{preflightTestRouter{}},
		[]middlewares.Middleware{
			middlewares.NewCorsMiddleware([]string{"http://localhost:5173"}),
		},
	)

	request := httptest.NewRequest(
		http.MethodOptions,
		"/api/v1/market/screenings",
		nil,
	)
	request.Header.Set("Origin", "http://localhost:5173")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	recorder := httptest.NewRecorder()

	engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allow origin = %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, PUT, PATCH, DELETE, OPTIONS" {
		t.Fatalf("allow methods = %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type, Authorization, X-Request-Id, Idempotency-Key" {
		t.Fatalf("allow headers = %q", got)
	}
}

func TestRegisterRoutesRejectsPreflightFromUnknownOrigin(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	RegisterRoutes(
		engine,
		[]Router{preflightTestRouter{}},
		[]middlewares.Middleware{
			middlewares.NewCorsMiddleware([]string{"http://localhost:5173"}),
		},
	)

	request := httptest.NewRequest(
		http.MethodOptions,
		"/api/v1/market/screenings",
		nil,
	)
	request.Header.Set("Origin", "http://localhost:4173")
	recorder := httptest.NewRecorder()

	engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("preflight status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

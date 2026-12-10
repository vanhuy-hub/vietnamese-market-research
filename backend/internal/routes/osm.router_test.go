package routes

import (
	"app/internal/handlers"
	"app/internal/services"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestOSMRouterRegistersAllEndpoints(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := NewOSMRouter(handlers.NewOSMHandler(services.NewOSMService(nil)))
	router.Register(engine.Group("/api/v1"))

	want := map[string]bool{
		"GET /api/v1/osm/layers":              false,
		"GET /api/v1/osm/features":            false,
		"GET /api/v1/osm/features/:featureID": false,
		"GET /api/v1/osm/summary":             false,
	}
	for _, route := range engine.Routes() {
		key := route.Method + " " + route.Path
		if _, exists := want[key]; exists {
			want[key] = true
		}
	}
	for route, registered := range want {
		if !registered {
			t.Errorf("route %s was not registered", route)
		}
	}
}

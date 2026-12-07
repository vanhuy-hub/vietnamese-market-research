package routes

import (
	"app/internal/handlers"
	"app/internal/services"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMarketRouterRegistersAllMarketEndpoints(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	engine := gin.New()
	handler := handlers.NewMarketHandler(
		services.NewMarketService(nil),
	)
	router := NewMarketRouter(handler)
	router.Register(engine.Group("/api/v1"))

	want := map[string]bool{
		"GET /api/v1/market/areas/:areaID/indicators":                       false,
		"GET /api/v1/market/areas/:areaID/years":                            false,
		"GET /api/v1/market/areas/:areaID/indicators/:indicatorCode/series": false,
		"GET /api/v1/market/indicators":                                     false,
		"GET /api/v1/market/indicators/:indicatorCode":                      false,
		"GET /api/v1/market/map-layers/:indicatorCode":                      false,
		"GET /api/v1/market/rankings/:indicatorCode":                        false,
		"POST /api/v1/market/screenings":                                    false,
		"GET /api/v1/market/areas/:areaID/highlights":                       false,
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

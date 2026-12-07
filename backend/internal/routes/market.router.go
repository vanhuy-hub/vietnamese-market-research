package routes

import (
	"app/internal/handlers"

	"github.com/gin-gonic/gin"
)

type MarketRouter struct {
	handler *handlers.MarketHandler
}

func NewMarketRouter(
	handler *handlers.MarketHandler,
) Router {
	return &MarketRouter{
		handler: handler,
	}
}

func (router *MarketRouter) Register(
	apiV1 *gin.RouterGroup,
) {
	marketGroup := apiV1.Group("/market")

	marketGroup.GET(
		"/areas/:areaID/indicators",
		router.handler.GetAreaIndicators,
	)

	marketGroup.GET(
		"/areas/:areaID/years",
		router.handler.ListAvailableYears,
	)

	marketGroup.GET(
		"/areas/:areaID/highlights",
		router.handler.GetAreaHighlights,
	)

	marketGroup.GET(
		"/areas/:areaID/indicators/:indicatorCode/series",
		router.handler.GetIndicatorSeries,
	)

	marketGroup.GET(
		"/indicators",
		router.handler.ListAvailableIndicators,
	)

	marketGroup.GET(
		"/indicators/:indicatorCode",
		router.handler.GetIndicatorDefinition,
	)

	marketGroup.GET(
		"/map-layers/:indicatorCode",
		router.handler.GetMapLayer,
	)

	marketGroup.GET(
		"/rankings/:indicatorCode",
		router.handler.ListRankings,
	)

	marketGroup.POST(
		"/screenings",
		router.handler.ScreenAreas,
	)
}

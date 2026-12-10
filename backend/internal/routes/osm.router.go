package routes

import (
	"app/internal/handlers"

	"github.com/gin-gonic/gin"
)

type OSMRouter struct {
	handler *handlers.OSMHandler
}

func NewOSMRouter(handler *handlers.OSMHandler) Router {
	return &OSMRouter{handler: handler}
}

func (router *OSMRouter) Register(apiV1 *gin.RouterGroup) {
	group := apiV1.Group("/osm")
	group.GET("/layers", router.handler.ListLayers)
	group.GET("/features", router.handler.ListFeatures)
	group.GET("/features/:featureID", router.handler.GetFeatureByID)
	group.GET("/summary", router.handler.GetSummary)
}

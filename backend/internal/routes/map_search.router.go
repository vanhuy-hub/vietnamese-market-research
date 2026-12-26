package routes

import (
	"app/internal/handlers"
	"github.com/gin-gonic/gin"
)

type MapSearchRouter struct { handler *handlers.MapSearchHandler }
func NewMapSearchRouter(h *handlers.MapSearchHandler) Router { return &MapSearchRouter{handler:h} }
func (r *MapSearchRouter) Register(api *gin.RouterGroup) {
	group := api.Group("/map-search")
	group.GET("/suggestions", r.handler.Suggestions)
	group.GET("/resolve", r.handler.Resolve)
}

package routes

import (
	"app/internal/handlers"
	"github.com/gin-gonic/gin"
)

type PlanningRouter struct { handler *handlers.PlanningHandler }
func NewPlanningRouter(h *handlers.PlanningHandler) Router {return &PlanningRouter{handler:h}}
func (r *PlanningRouter) Register(api *gin.RouterGroup) {
	group:=api.Group("/planning")
	group.GET("/layers",r.handler.Layers)
	group.GET("/coverage",r.handler.Coverage)
	group.GET("/features",r.handler.Features)
	group.GET("/features/:featureID",r.handler.Feature)
}

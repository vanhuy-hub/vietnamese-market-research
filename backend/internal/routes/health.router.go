package routes

import (
	"app/internal/handlers"

	"github.com/gin-gonic/gin"
)

type HealthRouter struct {
	handler *handlers.HealthHandler
}

func NewHealthRouter(handler *handlers.HealthHandler) Router {
	return &HealthRouter{
		handler: handler,
	}
}

func (router *HealthRouter) Register(group *gin.RouterGroup) {
	group.Group("/health")
	{
		group.GET("/ping", router.handler.Health)
	}
}

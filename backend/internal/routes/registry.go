package routes

import (
	"app/internal/middlewares"

	"github.com/gin-gonic/gin"
)

func RegisterRoutes(
	engine *gin.Engine,
	routers []Router,
	middlewareSet []middlewares.Middleware,
) {
	apiV1 := engine.Group("/api/v1")

	for _, middlewareItem := range middlewareSet {
		apiV1.Use(middlewareItem.Middleware())
	}

	for _, router := range routers {
		router.Register(apiV1)
	}
}

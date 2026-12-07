package routes

import (
	"app/internal/middlewares"
	"net/http"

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

	// A browser sends OPTIONS before JSON POST/PATCH/DELETE requests. Gin only
	// executes group middleware for a matched route, so the catch-all route is
	// required for the CORS middleware to answer preflight requests.
	apiV1.OPTIONS("/*path", func(ctx *gin.Context) {
		ctx.Status(http.StatusNoContent)
	})

	for _, router := range routers {
		router.Register(apiV1)
	}
}

package routes

import (
    "app/internal/handlers"
    "github.com/gin-gonic/gin"
)

type EnterpriseRouter struct { handler *handlers.EnterpriseHandler }

func NewEnterpriseRouter(handler *handlers.EnterpriseHandler) Router {
    return &EnterpriseRouter{handler: handler}
}

func (r *EnterpriseRouter) Register(apiV1 *gin.RouterGroup) {
    apiV1.GET("/enterprises", r.handler.ListDirectory)
}

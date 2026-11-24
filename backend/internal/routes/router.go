package routes

import "github.com/gin-gonic/gin"

type Router interface {
	Register(group *gin.RouterGroup)
}

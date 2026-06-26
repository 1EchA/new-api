package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

func SetImageRouter(router *gin.Engine) {
	imageProxyRouter := router.Group("/v1")
	imageProxyRouter.Use(middleware.RouteTag("relay"))
	{
		imageProxyRouter.GET("/images/content/:token", controller.ImageProxy)
	}
}

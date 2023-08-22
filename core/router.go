package core

import (
	"trcb/internal/router"

	"github.com/gin-gonic/gin"
)

func Routers() *gin.Engine {
	Router := gin.Default()
	api := Router.Group("/api")
	{
		router.RouterGroupApp.ReadRouter.Init(api)
		router.RouterGroupApp.WriteRouter.Init(api)
		router.RouterGroupApp.SysRouter.Init(api)
	}
	return Router
}

package core

import (
	"trcb/global"
	"trcb/internal/router"

	"github.com/gin-gonic/gin"
)

func Routers() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	Router := gin.Default()

	// 对设备密码进行校验
	if len(global.GVA_CONFIG.Local.Accouts) != 0 {
		Router.Use(gin.BasicAuth(global.GVA_CONFIG.Local.Accouts))
	}

	api := Router.Group("/api")
	{
		router.RouterGroupApp.ReadRouter.Init(api)
		router.RouterGroupApp.WriteRouter.Init(api)
		router.RouterGroupApp.SysRouter.Init(api)
		router.RouterGroupApp.ConfigRouter.Init(api)
	}

	return Router
}

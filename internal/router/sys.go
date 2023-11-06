package router

import (
	"trcb/internal/api"

	"github.com/gin-gonic/gin"
)

type SysRouter struct{}

func (s *SysRouter) Init(group *gin.RouterGroup) {
	sys := group.Group("/sys")
	sys.GET("/model", api.ApiGroupApp.SysApi.Model)
	sys.GET("/dev", api.ApiGroupApp.SysApi.Devices)
	sys.GET("/protocols", api.ApiGroupApp.SysApi.Protocols)
	sys.GET("/params", api.ApiGroupApp.SysApi.Params)
	sys.POST("/init", api.ApiGroupApp.InitDefaultApi.InitDefault)
}

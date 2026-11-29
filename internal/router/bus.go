package router

import (
	"trcb/internal/api"

	"github.com/gin-gonic/gin"
)

// BusRouter 局域协同总线接口。
type BusRouter struct{}

func (s *BusRouter) Init(group *gin.RouterGroup) {
	// slave 主动连进来的入口（升级为 WebSocket）
	group.GET("/bus/ws", api.ApiGroupApp.BusApi.WS)

	v1 := group.Group("/v1")
	// 登录（在认证中间件白名单内）
	v1.POST("/login", api.ApiGroupApp.AuthApi.Login)
	v1.POST("/logout", api.ApiGroupApp.AuthApi.Logout)
	v1.GET("/me", api.ApiGroupApp.AuthApi.Me)

	v1.GET("/bus/peers", api.ApiGroupApp.BusApi.Peers)
	v1.GET("/bus/config", api.ApiGroupApp.BusConfigApi.Get)
	v1.PUT("/bus/config", api.ApiGroupApp.BusConfigApi.Update)
	v1.POST("/bus/dispatch", api.ApiGroupApp.BusApi.Dispatch)

	// 北向连接层状态（队列深度 / 投递计数）
	v1.GET("/north", api.ApiGroupApp.NorthApi.Stats)
	v1.GET("/north/config", api.ApiGroupApp.NorthConfigApi.Get)
	v1.PUT("/north/config", api.ApiGroupApp.NorthConfigApi.Update)
}

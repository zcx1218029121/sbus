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
	// 上报节奏与范围（热生效）
	v1.GET("/report/config", api.ApiGroupApp.ReportApi.Get)
	v1.PUT("/report/config", api.ApiGroupApp.ReportApi.Update)
	v1.POST("/report/script/test", api.ApiGroupApp.ReportApi.TestScript)
	v1.GET("/north/config", api.ApiGroupApp.NorthConfigApi.Get)
	v1.PUT("/north/config", api.ApiGroupApp.NorthConfigApi.Update)

	// 主题适配规则：新平台加一条规则即可，不用改代码
	// 编排编辑器用的点位选项（含从机模型）
	v1.GET("/point-options", api.ApiGroupApp.PointApi.Options)

	// 已注册的解析协议（裸 TCP 用）
	v1.GET("/north/codecs", api.ApiGroupApp.NorthTopicApi.Codecs)
	// 多平台：通道列表（每个平台一条）
	v1.GET("/north/channels", api.ApiGroupApp.NorthChannelApi.List)
	v1.POST("/north/channels", api.ApiGroupApp.NorthChannelApi.Save)
	v1.DELETE("/north/channels/:id", api.ApiGroupApp.NorthChannelApi.Delete)
	v1.GET("/north/topics", api.ApiGroupApp.NorthTopicApi.List)
	v1.POST("/north/topics", api.ApiGroupApp.NorthTopicApi.Create)
	v1.PUT("/north/topics/:id", api.ApiGroupApp.NorthTopicApi.Update)
	v1.DELETE("/north/topics/:id", api.ApiGroupApp.NorthTopicApi.Delete)
	v1.POST("/north/topics/test", api.ApiGroupApp.NorthTopicApi.Test)
}

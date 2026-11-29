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
	v1.GET("/bus/peers", api.ApiGroupApp.BusApi.Peers)
	v1.POST("/bus/dispatch", api.ApiGroupApp.BusApi.Dispatch)
}

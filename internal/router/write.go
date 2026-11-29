package router

import (
	"trcb/internal/api"

	"github.com/gin-gonic/gin"
)

type WriteRouter struct {
}

func (s *WriteRouter) Init(group *gin.RouterGroup) {
	group.POST("/write", api.ApiGroupApp.WriteApi.WriteApi)
	// /api/fun 执行任意 Lua，是 RCE 面。
	// slave 之间的调度改走总线（/api/bus/ws，带共享密钥），这里只留本机调用。
	group.POST("/fun", localOnly(), api.ApiGroupApp.WriteApi.FunApi)
}

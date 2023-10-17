package router

import (
	"trcb/internal/api"

	"github.com/gin-gonic/gin"
)

type WriteRouter struct {
}

func (s *WriteRouter) Init(group *gin.RouterGroup) {
	group.POST("/write", api.ApiGroupApp.WriteApi.WriteApi)
	group.POST("/fun", api.ApiGroupApp.WriteApi.FunApi)
}

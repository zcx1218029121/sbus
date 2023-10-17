package router

import (
	"trcb/internal/api"

	"github.com/gin-gonic/gin"
)

type ReadRouter struct{}

func (s *ReadRouter) Init(group *gin.RouterGroup) {
	read := group.Group("/read")
	read.GET("/one", api.ApiGroupApp.ReadApi.ReadOne)
	read.GET("/all", api.ApiGroupApp.ReadApi.ReadAll)
	read.POST("/manual", api.ApiGroupApp.ReadApi.Manual)
}

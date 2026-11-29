package router

import (
	"trcb/internal/api"

	"github.com/gin-gonic/gin"
)

// ConfigRouter 物模型配置接口（v1）。
type ConfigRouter struct{}

func (s *ConfigRouter) Init(group *gin.RouterGroup) {
	v1 := group.Group("/v1")

	// 物模型
	v1.GET("/models", api.ApiGroupApp.ConfigApi.ListModels)
	v1.POST("/models/validate", api.ApiGroupApp.ConfigApi.ValidateModel)
	v1.GET("/models/:id", api.ApiGroupApp.ConfigApi.GetModel)
	v1.PUT("/models/:id", api.ApiGroupApp.ConfigApi.PutModel)
	v1.DELETE("/models/:id", api.ApiGroupApp.ConfigApi.DeleteModel)

	// 协议自描述：地址格式等，供前端渲染点位配置表单
	v1.GET("/protocols", api.ApiGroupApp.ConfigApi.ListProtocolMetas)

	// 任务定义（编排与下发解耦：定时/手动触发，不必依赖北向命令）
	v1.GET("/jobs", api.ApiGroupApp.JobApi.List)
	v1.GET("/step-templates", api.ApiGroupApp.JobApi.Templates)
	v1.POST("/jobs", api.ApiGroupApp.JobApi.Create)
	v1.GET("/jobs/:id", api.ApiGroupApp.JobApi.Get)
	v1.PUT("/jobs/:id", api.ApiGroupApp.JobApi.Update)
	v1.DELETE("/jobs/:id", api.ApiGroupApp.JobApi.Delete)
	v1.POST("/jobs/:id/run", api.ApiGroupApp.JobApi.Run)

	// 编排任务入口：与 MQTT 下发同一条链路，便于联调与排障
	v1.POST("/branch", api.ApiGroupApp.BranchApi.Create)
	v1.GET("/branch/:seq", api.ApiGroupApp.BranchApi.Get)
	v1.GET("/branch", api.ApiGroupApp.BranchApi.List)

	// 运行时只读视图：当前值快照，不触发采集
	v1.GET("/live", api.ApiGroupApp.LiveApi.Snapshot)

	// 通道：改串口参数会热重建设备与该通道上的采集任务
	v1.GET("/channels", api.ApiGroupApp.ConfigApi.ListChannels)
	v1.PUT("/channels/:id", api.ApiGroupApp.ConfigApi.PutChannel)
	v1.DELETE("/channels/:id", api.ApiGroupApp.ConfigApi.DeleteChannel)
}

package api

import (
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// PointApi 流程编排用的点位选项。
type PointApi struct{}

// Options 返回编排编辑器可选的模型与点位。
//
// 只取本机配置是不够的：从机的模型在本机配置库里不存在（它们由从机自己
// 采集、经总线汇总上来），但实时库里已经有这些点位的当前值，读点位是能
// 用的。所以这里把两边合并：
//
//	本机配置库  提供完整模型与点位（即使还没采集到数据）
//	实时库      补充从机模型（已汇总到本机）
//	总线成员表  给从机模型标注归属节点，写入时需要据此路由
func (a *PointApi) Options(ctx *gin.Context) {
	response.OkWithData(gin.H{"items": mergedModels(true)}, ctx)
}

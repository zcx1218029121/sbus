package api

import (
	"trcb/global"
	"trcb/internal/app/reportcfg"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// ReportApi 北向上报节奏与范围。
type ReportApi struct{}

// Get 当前上报配置。
func (a *ReportApi) Get(ctx *gin.Context) {
	if global.GVA_REPORTCFG == nil {
		response.FailWithMessage("上报配置未初始化", ctx)
		return
	}
	response.OkWithData(global.GVA_REPORTCFG.Get(), ctx)
}

// Update 保存并立即生效。
func (a *ReportApi) Update(ctx *gin.Context) {
	var req reportcfg.Settings
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	if req.FullIntervalSec > 86400 || req.ChangeIntervalSec > 86400 {
		response.FailWithMessage("间隔不能超过 86400 秒", ctx)
		return
	}
	if global.ApplyReportConfig == nil {
		response.FailWithMessage("上报装配未初始化", ctx)
		return
	}
	if err := global.ApplyReportConfig(req); err != nil {
		response.FailWithMessage("保存失败: "+err.Error(), ctx)
		return
	}
	response.OkWithMessage("已保存并生效", ctx)
}

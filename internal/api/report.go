package api

import (
	"encoding/json"

	"trcb/global"
	"trcb/internal/app/reportcfg"
	"trcb/internal/north"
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

// TestScript 试跑上报报文脚本。
//
// sample 为空时用**当前实时值**，这样直接就能看到"现在这轮会上送什么"，
// 比让人手编一份假数据有用得多。
func (a *ReportApi) TestScript(ctx *gin.Context) {
	var req struct {
		Script string `json:"script"`
		Sample string `json:"sample"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	if req.Script == "" {
		response.FailWithMessage("脚本为空", ctx)
		return
	}

	var models any
	source := "sample"
	if req.Sample != "" {
		if err := json.Unmarshal([]byte(req.Sample), &models); err != nil {
			response.FailWithMessage("样例报文解析失败: "+err.Error(), ctx)
			return
		}
	} else {
		source = "live"
		if global.GVA_STORE == nil {
			response.FailWithMessage("状态存储不可用", ctx)
			return
		}
		models = global.GVA_STORE.All()
	}

	gid := ""
	if global.GVA_CONFIG != nil {
		gid = global.GVA_CONFIG.Local.Number
	}

	msgs, err := north.AssembleReport(req.Script, models, gid)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}

	out := make([]gin.H, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, gin.H{"topic": m.Topic, "payload": string(m.Payload)})
	}
	response.OkWithData(gin.H{"source": source, "messages": out}, ctx)
}

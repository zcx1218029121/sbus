package api

import (
	"trcb"
	"trcb/conf"
	"trcb/global"
	"trcb/internal/app/configsvc"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// ConfigApi 物模型配置的读写接口。
//
// 写入路径是唯一入口：校验 -> 落库 -> 只重建受影响的采集任务。
// 通道（串口/网口）保持只读：改串口属于部署变更，不适合走网页。
type ConfigApi struct{}

func cfgSvc() *configsvc.Service { return global.GVA_CFGSVC }

// ListModels 列出全部物模型（含点位）。
// ListModels 物模型列表。
//
// 默认只返回本机配置库里的模型（配置编辑面就该只看本机）。
// 带 scope=all 时返回合并结果，每项带 source（local/remote）与 node，
// 供"需要选到从机模型"的下拉使用（编排点位、全量上报等）。
func (a *ConfigApi) ListModels(ctx *gin.Context) {
	if ctx.Query("scope") == "all" {
		response.OkWithData(mergedModels(true), ctx)
		return
	}

	svc := cfgSvc()
	if svc == nil {
		response.FailWithMessage("配置服务未初始化", ctx)
		return
	}
	list, err := svc.List()
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(list, ctx)
}

// GetModel 读取单个物模型。
func (a *ConfigApi) GetModel(ctx *gin.Context) {
	svc := cfgSvc()
	if svc == nil {
		response.FailWithMessage("配置服务未初始化", ctx)
		return
	}
	m, err := svc.Get(ctx.Param("id"))
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(m, ctx)
}

// PutModel 创建或全量更新一个物模型（含点位）。
//
// 校验不通过时返回 400 语义（code=7）且**不落库**，响应体里带 issues 明细。
func (a *ConfigApi) PutModel(ctx *gin.Context) {
	svc := cfgSvc()
	if svc == nil {
		response.FailWithMessage("配置服务未初始化", ctx)
		return
	}

	body := &trcb.Model{}
	if err := ctx.BindJSON(body); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	// 路径参数优先，避免 body 与 URL 不一致
	body.ID = ctx.Param("id")

	rep, err := svc.Save(*body)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	if rep.Errors > 0 {
		response.FailWithDetailed(rep, "配置校验失败，未写入", ctx)
		return
	}
	response.OkWithData(rep, ctx)
}

// DeleteModel 删除物模型并停止其采集任务。
func (a *ConfigApi) DeleteModel(ctx *gin.Context) {
	svc := cfgSvc()
	if svc == nil {
		response.FailWithMessage("配置服务未初始化", ctx)
		return
	}
	if err := svc.Delete(ctx.Param("id")); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.Ok(ctx)
}

// PutChannel 创建或更新通道，并热重建该通道上的采集任务。
func (a *ConfigApi) PutChannel(ctx *gin.Context) {
	svc := cfgSvc()
	if svc == nil {
		response.FailWithMessage("配置服务未初始化", ctx)
		return
	}

	body := &conf.Device{}
	if err := ctx.BindJSON(body); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}

	rep, err := svc.SaveChannel(ctx.Param("id"), *body)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	if rep.Errors > 0 {
		response.FailWithDetailed(rep, "配置校验失败，未写入", ctx)
		return
	}
	response.OkWithData(rep, ctx)
}

// DeleteChannel 删除通道。仍被模型引用时会拒绝。
func (a *ConfigApi) DeleteChannel(ctx *gin.Context) {
	svc := cfgSvc()
	if svc == nil {
		response.FailWithMessage("配置服务未初始化", ctx)
		return
	}
	if err := svc.DeleteChannel(ctx.Param("id")); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.Ok(ctx)
}

// ValidateModel 只校验不落库，供前端保存前预检。
func (a *ConfigApi) ValidateModel(ctx *gin.Context) {
	svc := cfgSvc()
	if svc == nil {
		response.FailWithMessage("配置服务未初始化", ctx)
		return
	}

	body := &trcb.Model{}
	if err := ctx.BindJSON(body); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}

	rep, err := svc.Validate(*body)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(rep, ctx)
}

// ListProtocolMetas 返回已注册协议与各自的地址配置结构。
//
// 前端的点位编辑表单据此渲染：不同协议（modbus / 645 / 将来的 698）
// 地址构成不同，不该让用户对着一个自由输入框手敲。
// 地址格式由驱动自己声明（见各驱动的 registerProtocolMeta），
// 新增协议不需要改前端。
func (a *ConfigApi) ListProtocolMetas(ctx *gin.Context) {
	response.OkWithData(map[string]interface{}{
		"supported": trcb.Supportprotocols(),
		"metas":     trcb.ProtocolMetas(),
	}, ctx)
}

// ListChannels 列出通道（只读）。
func (a *ConfigApi) ListChannels(ctx *gin.Context) {
	store := global.GVA_CFGSTORE
	if store == nil {
		response.FailWithMessage("配置库未初始化", ctx)
		return
	}
	channels, err := store.Channels()
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(channels, ctx)
}

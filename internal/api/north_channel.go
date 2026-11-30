package api

import (
	"strconv"

	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/north"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// NorthChannelApi 北向通道（一个通道对应一个平台）。
//
// 多平台同时上报时，每个平台一条记录：各自传输、地址、主题，
// 入站规则按通道隔离（NorthTopic.Channel）。
type NorthChannelApi struct{}

// List 全部通道。
func (a *NorthChannelApi) List(ctx *gin.Context) {
	if global.GVA_CFGSTORE == nil {
		response.FailWithMessage("配置库不可用", ctx)
		return
	}
	rows, err := global.GVA_CFGSTORE.NorthChannels()
	if err != nil {
		response.FailWithMessage("查询失败: "+err.Error(), ctx)
		return
	}

	out := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		item := gin.H{
			"id": r.ID, "name": r.Name, "enabled": r.Enabled, "type": r.Type,
			"tcpAddr": r.TCPAddr, "tcpCodec": r.TCPCodec, "callBack": r.CallBack,
			"broker": r.Broker, "username": r.Username, "hasPassword": r.Password != "",
			"reportTopic": r.ReportTopic, "sendTopic": r.SendTopic,
			"receiveTopic": r.ReceiveTopic, "clientId": r.ClientID,
			"reportScript": r.ReportScript, "reportIntervalSec": r.ReportIntervalSec,
		}
		// 带上运行期状态：双发时才能看出哪一路在丢包
		if global.NorthChannelStats != nil {
			if st, ok := global.NorthChannelStats(r.Name); ok {
				item["state"] = st["state"]
				item["queued"] = st["queued"]
				item["sent"] = st["sent"]
				item["failed"] = st["failed"]
				item["dropped"] = st["dropped"]
			}
		}
		out = append(out, item)
	}
	response.OkWithData(gin.H{"total": len(out), "items": out}, ctx)
}

type channelReq struct {
	Name         string `json:"name"`
	Enabled      bool   `json:"enabled"`
	Type         string `json:"type"`
	TCPAddr      string `json:"tcpAddr"`
	TCPCodec     string `json:"tcpCodec"`
	CallBack     string `json:"callBack"`
	Broker       string `json:"broker"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	ReportTopic  string `json:"reportTopic"`
	SendTopic    string `json:"sendTopic"`
	ReceiveTopic string `json:"receiveTopic"`
	ClientID     string `json:"clientId"`
	// ReportScript 本通道的上报组装脚本；留空用全局脚本
	ReportScript string `json:"reportScript"`
	// ReportIntervalSec 本通道的自动上报间隔（秒），0 表示不自动上报
	ReportIntervalSec uint `json:"reportIntervalSec"`
}

func (r channelReq) toModel(existing *cfgsql.NorthChannel) cfgsql.NorthChannel {
	c := cfgsql.NorthChannel{
		Name: r.Name, Enabled: r.Enabled, Type: r.Type,
		TCPAddr: r.TCPAddr, TCPCodec: r.TCPCodec, CallBack: r.CallBack,
		Broker: r.Broker, Username: r.Username, Password: r.Password,
		ReportTopic: r.ReportTopic, SendTopic: r.SendTopic,
		ReceiveTopic: r.ReceiveTopic, ClientID: r.ClientID,
		ReportScript:      r.ReportScript,
		ReportIntervalSec: r.ReportIntervalSec,
	}
	if existing != nil {
		c.ID = existing.ID
		// 不回传密码时沿用旧值，避免编辑时把密码清空
		if r.Password == "" {
			c.Password = existing.Password
		}
	}
	return c
}

// Save 新增或更新通道。按名字匹配。
func (a *NorthChannelApi) Save(ctx *gin.Context) {
	var req channelReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	if req.Name == "" {
		response.FailWithMessage("通道名不能为空", ctx)
		return
	}

	cfg := confOf(req)
	if err := north.ValidateConfig(cfg); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}

	rows, err := global.GVA_CFGSTORE.NorthChannels()
	if err != nil {
		response.FailWithMessage("查询失败: "+err.Error(), ctx)
		return
	}
	var existing *cfgsql.NorthChannel
	for i := range rows {
		if rows[i].Name == req.Name {
			existing = &rows[i]
		}
	}

	saved, err := global.GVA_CFGSTORE.SaveNorthChannel(req.toModel(existing))
	if err != nil {
		response.FailWithMessage("保存失败: "+err.Error(), ctx)
		return
	}
	if err := reapplyChannels(); err != nil {
		response.FailWithMessage("已保存，但重建通道失败: "+err.Error(), ctx)
		return
	}
	response.OkWithData(gin.H{"id": saved.ID}, ctx)
}

// Delete 删除通道及其规则。
func (a *NorthChannelApi) Delete(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		response.FailWithMessage("id 无效", ctx)
		return
	}
	if err := global.GVA_CFGSTORE.DeleteNorthChannel(uint(id)); err != nil {
		response.FailWithMessage("删除失败: "+err.Error(), ctx)
		return
	}
	if err := reapplyChannels(); err != nil {
		response.FailWithMessage("已删除，但重建通道失败: "+err.Error(), ctx)
		return
	}
	response.Ok(ctx)
}

// reapplyChannels 改动后重建全部通道。
func reapplyChannels() error {
	if global.ReloadNorthChannels == nil {
		return nil
	}
	return global.ReloadNorthChannels()
}

// confOf 通道记录 → 校验用的单通道配置。
func confOf(r channelReq) conf.North {
	return conf.North{
		Type: r.Type, TCPAddr: r.TCPAddr, TCPCodec: r.TCPCodec, CallBack: r.CallBack,
		Broker: r.Broker, Username: r.Username, Password: r.Password,
		ReportTopic: r.ReportTopic, SendTopic: r.SendTopic,
		ReceiveTopic: r.ReceiveTopic, ClientID: r.ClientID,
	}
}

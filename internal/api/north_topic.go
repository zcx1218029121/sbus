package api

import (
	"strconv"

	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/app/ingress"
	"trcb/internal/app/uplink"
	"trcb/internal/seam"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// NorthTopicApi 北向主题适配规则。
//
// 新平台接入时只需要加一条「主题 + 转换脚本」，不用改代码、不用重启。
type NorthTopicApi struct{}

// List 全部规则。
func (a *NorthTopicApi) List(ctx *gin.Context) {
	if global.GVA_CFGSTORE == nil {
		response.FailWithMessage("配置库不可用", ctx)
		return
	}
	rows, err := global.GVA_CFGSTORE.NorthTopics()
	if err != nil {
		response.FailWithMessage("查询失败: "+err.Error(), ctx)
		return
	}

	out := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		out = append(out, gin.H{
			"id":        r.ID,
			"direction": r.Direction,
			"topic":     r.Topic,
			"script":    r.Script,
			"note":      r.Note,
			"enabled":   r.Enabled,
		})
	}
	response.OkWithData(gin.H{"total": len(out), "items": out}, ctx)
}

type northTopicReq struct {
	Direction string `json:"direction"`
	Topic     string `json:"topic"`
	Script    string `json:"script"`
	Note      string `json:"note"`
	Enabled   bool   `json:"enabled"`
}

func toNorthTopic(req northTopicReq, id uint) (cfgsql.NorthTopic, error) {
	if req.Direction != cfgsql.TopicIn && req.Direction != cfgsql.TopicOut {
		return cfgsql.NorthTopic{}, errInvalid("direction 只能是 in 或 out")
	}
	if req.Script == "" {
		return cfgsql.NorthTopic{}, errInvalid("脚本不能为空")
	}
	if req.Direction == cfgsql.TopicIn && req.Topic == "" {
		return cfgsql.NorthTopic{}, errInvalid("入站规则必须填主题")
	}
	return cfgsql.NorthTopic{
		ID:        id,
		Direction: req.Direction,
		Topic:     req.Topic,
		Script:    req.Script,
		Note:      req.Note,
		Enabled:   req.Enabled,
	}, nil
}

// Create 新增规则。
func (a *NorthTopicApi) Create(ctx *gin.Context) {
	var req northTopicReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	t, err := toNorthTopic(req, 0)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}

	saved, err := global.GVA_CFGSTORE.SaveNorthTopic(t)
	if err != nil {
		response.FailWithMessage("保存失败: "+err.Error(), ctx)
		return
	}
	reapplyNorth(ctx)
	response.OkWithData(gin.H{"id": saved.ID}, ctx)
}

// Update 修改规则。
func (a *NorthTopicApi) Update(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		response.FailWithMessage("id 无效", ctx)
		return
	}

	var req northTopicReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	t, err := toNorthTopic(req, uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}

	if _, err := global.GVA_CFGSTORE.SaveNorthTopic(t); err != nil {
		response.FailWithMessage("保存失败: "+err.Error(), ctx)
		return
	}
	reapplyNorth(ctx)
	response.Ok(ctx)
}

// Delete 删除规则。
func (a *NorthTopicApi) Delete(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		response.FailWithMessage("id 无效", ctx)
		return
	}
	if err := global.GVA_CFGSTORE.DeleteNorthTopic(uint(id)); err != nil {
		response.FailWithMessage("删除失败: "+err.Error(), ctx)
		return
	}
	reapplyNorth(ctx)
	response.Ok(ctx)
}

// Test 用一段样例报文试跑脚本，返回转换结果。
//
// 适配工作没有它基本没法调：改一行脚本就得知道映射结果对不对。
func (a *NorthTopicApi) Test(ctx *gin.Context) {
	var req struct {
		Direction string `json:"direction"`
		Topic     string `json:"topic"`
		Script    string `json:"script"`
		Sample    string `json:"sample"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}

	if req.Direction == cfgsql.TopicOut {
		ad := uplink.NewOutRules([]uplink.OutRule{{Topic: req.Topic, Script: req.Script, Enabled: true}})
		msgs, err := ad.Apply("report", []byte(req.Sample))
		if err != nil {
			response.FailWithMessage(err.Error(), ctx)
			return
		}
		out := make([]gin.H, 0, len(msgs))
		for _, m := range msgs {
			out = append(out, gin.H{"topic": m.Topic, "payload": string(m.Payload)})
		}
		response.OkWithData(gin.H{"messages": out}, ctx)
		return
	}

	ing := ingress.New([]ingress.Rule{{Topic: req.Topic, Script: req.Script, Enabled: true}})
	mb, ok, err := ing.Accept(req.Topic, []byte(req.Sample))
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	if !ok {
		response.OkWithData(gin.H{"dropped": true}, ctx)
		return
	}
	response.OkWithData(gin.H{"task": mb}, ctx)
}

// reapplyNorth 规则变动后重建北向通道，让订阅与适配立即生效。
func reapplyNorth(ctx *gin.Context) {
	if global.ApplyNorthConfig == nil || global.GVA_CFGSTORE == nil {
		return
	}
	nc, err := global.GVA_CFGSTORE.NorthConfig()
	if err != nil {
		return
	}
	_ = global.ApplyNorthConfig(conf.North{
		Type:         nc.Type,
		TCPAddr:      nc.TCPAddr,
		TCPCodec:     nc.TCPCodec,
		CallBack:     nc.CallBack,
		Broker:       nc.Broker,
		Username:     nc.Username,
		Password:     nc.Password,
		ReportTopic:  nc.ReportTopic,
		SendTopic:    nc.SendTopic,
		ReceiveTopic: nc.ReceiveTopic,
		ClientID:     nc.ClientID,
	})
}

type errInvalid string

func (e errInvalid) Error() string { return string(e) }

// Codecs 列出已注册的解析协议。
//
// 私有协议注册进来后，页面下拉自动出现，不需要改前端。
func (a *NorthTopicApi) Codecs(ctx *gin.Context) {
	items := make([]gin.H, 0, 4)
	for _, name := range seam.CodecNames() {
		c, err := seam.CodecByName(name)
		if err != nil {
			continue
		}
		frames := make([]gin.H, 0, 4)
		for _, f := range seam.FramesOf(c) {
			frames = append(frames, gin.H{"kind": f.Kind, "name": f.Name, "desc": f.Desc})
		}
		items = append(items, gin.H{"name": name, "frames": frames})
	}
	response.OkWithData(gin.H{"items": items}, ctx)
}

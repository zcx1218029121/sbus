package api

import (
	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/north"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// NorthConfigApi 北向连接层配置。
//
// 与总线一样：配置存库、页面可改、改完即时生效（重建 Link 与 Gateway）。
type NorthConfigApi struct{}

func currentNorth(cfg *conf.North) (hasPassword bool) {
	if global.GVA_CFGSTORE == nil {
		return false
	}
	nc, err := global.GVA_CFGSTORE.NorthConfig()
	if err != nil {
		return false
	}
	*cfg = conf.North{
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
	}
	return nc.Password != ""
}

// Get 读取北向配置与当前状态。
func (a *NorthConfigApi) Get(ctx *gin.Context) {
	var cfg conf.North
	hasPassword := currentNorth(&cfg)
	cfg.Password = "" // 不回传明文

	// 多应用之后没有单一网关：合计由装配层提供
	stats := gin.H{"enabled": false}
	if global.NorthStats != nil {
		stats = gin.H(global.NorthStats())
	} else if gw := global.GetNorth(); gw != nil {
		st := gw.Stats()
		stats = gin.H{
			"enabled": true,
			"link":    st.Link,
			"state":   st.State,
			"queued":  st.Queued,
			"sent":    st.Sent,
			"failed":  st.Failed,
			"dropped": st.Dropped,
			"deduped": st.Deduped,
		}
	}

	response.OkWithData(gin.H{
		"config":      cfg,
		"hasPassword": hasPassword,
		"stats":       stats,
	}, ctx)
}

// Update 保存并立即应用北向配置。
func (a *NorthConfigApi) Update(ctx *gin.Context) {
	var req struct {
		Type         string  `json:"type"`
		TCPAddr      string  `json:"tcpAddr"`
		TCPCodec     string  `json:"tcpCodec"`
		CallBack     string  `json:"callBack"`
		Broker       string  `json:"broker"`
		Username     string  `json:"username"`
		Password     *string `json:"password"`
		ReportTopic  string  `json:"reportTopic"`
		SendTopic    string  `json:"sendTopic"`
		ReceiveTopic string  `json:"receiveTopic"`
		ClientID     string  `json:"clientId"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}

	cfg := conf.North{
		Type:         req.Type,
		TCPAddr:      req.TCPAddr,
		TCPCodec:     req.TCPCodec,
		CallBack:     req.CallBack,
		Broker:       req.Broker,
		Username:     req.Username,
		ReportTopic:  req.ReportTopic,
		SendTopic:    req.SendTopic,
		ReceiveTopic: req.ReceiveTopic,
		ClientID:     req.ClientID,
	}

	// 页面拿不到明文密码，没传就沿用原来的
	var old conf.North
	currentNorth(&old)
	cfg.Password = old.Password
	if req.Password != nil {
		cfg.Password = *req.Password
	}

	if err := north.ValidateConfig(cfg); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}

	if err := global.GVA_CFGSTORE.SaveNorthConfig(cfgsql.NorthConfig{
		Type:         cfg.Type,
		TCPAddr:      cfg.TCPAddr,
		TCPCodec:     cfg.TCPCodec,
		CallBack:     cfg.CallBack,
		Broker:       cfg.Broker,
		Username:     cfg.Username,
		Password:     cfg.Password,
		ReportTopic:  cfg.ReportTopic,
		SendTopic:    cfg.SendTopic,
		ReceiveTopic: cfg.ReceiveTopic,
		ClientID:     cfg.ClientID,
	}); err != nil {
		response.FailWithMessage("保存失败: "+err.Error(), ctx)
		return
	}

	if global.ApplyNorthConfig == nil {
		response.FailWithMessage("北向装配未初始化", ctx)
		return
	}
	if err := global.ApplyNorthConfig(cfg); err != nil {
		response.FailWithMessage("已保存，但应用失败: "+err.Error(), ctx)
		return
	}

	response.OkWithMessage("已保存并生效", ctx)
}

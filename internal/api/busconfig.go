package api

import (
	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/bus"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// BusConfigApi 局域协同配置的读写。
//
// 配置以数据库为权威源，页面改完即时生效（总线会关闭后按新配置重建）。
type BusConfigApi struct{}

// Get 读取当前总线配置。
func (a *BusConfigApi) Get(ctx *gin.Context) {
	cfg := conf.Bus{}
	if global.GVA_CFGSTORE != nil {
		if bc, err := global.GVA_CFGSTORE.BusConfig(); err == nil {
			cfg = conf.Bus{
				Role:         bc.Role,
				NodeID:       bc.NodeID,
				MasterAddr:   bc.MasterAddr,
				Secret:       bc.Secret,
				HeartbeatSec: bc.HeartbeatSec,
				TelemetrySec: bc.TelemetrySec,
				OfflineQueue: bc.OfflineQueue,
			}
		}
	}

	// 密钥不回传明文，只告诉页面有没有配
	hasSecret := cfg.Secret != ""
	cfg.Secret = ""

	response.OkWithData(gin.H{
		"config":    cfg,
		"hasSecret": hasSecret,
		"defaultNodeId": func() string {
			if global.GVA_CONFIG != nil {
				return global.GVA_CONFIG.Local.Number
			}
			return ""
		}(),
	}, ctx)
}

// Update 保存并立即应用总线配置。
func (a *BusConfigApi) Update(ctx *gin.Context) {
	var req struct {
		Role       string `json:"role"`
		NodeID     string `json:"nodeId"`
		MasterAddr string `json:"masterAddr"`
		// Secret 用指针区分"没传"（保持原值）与"传空串"（清空）
		Secret       *string `json:"secret"`
		HeartbeatSec int     `json:"heartbeatSec"`
		TelemetrySec int     `json:"telemetrySec"`
		OfflineQueue int     `json:"offlineQueue"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}

	cfg := conf.Bus{
		Role:         req.Role,
		NodeID:       req.NodeID,
		MasterAddr:   req.MasterAddr,
		HeartbeatSec: req.HeartbeatSec,
		TelemetrySec: req.TelemetrySec,
		OfflineQueue: req.OfflineQueue,
	}

	// 页面拿不到明文密钥（接口不回传），所以没传就沿用原来的
	if global.GVA_CFGSTORE != nil {
		if bc, err := global.GVA_CFGSTORE.BusConfig(); err == nil {
			cfg.Secret = bc.Secret
		}
	}
	if req.Secret != nil {
		cfg.Secret = *req.Secret
	}

	if err := bus.ValidateConfig(cfg); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}

	if err := global.GVA_CFGSTORE.SaveBusConfig(cfgsqlBusConfig(cfg)); err != nil {
		response.FailWithMessage("保存失败: "+err.Error(), ctx)
		return
	}

	if global.ApplyBusConfig == nil {
		response.FailWithMessage("总线装配未初始化", ctx)
		return
	}
	if err := global.ApplyBusConfig(ctx.Request.Context(), cfg); err != nil {
		response.FailWithMessage("已保存，但应用失败: "+err.Error(), ctx)
		return
	}

	response.OkWithMessage("已保存并生效", ctx)
}

// cfgsqlBusConfig 转成存储层结构。
func cfgsqlBusConfig(cfg conf.Bus) cfgsql.BusConfig {
	return cfgsql.BusConfig{
		Role:         cfg.Role,
		NodeID:       cfg.NodeID,
		MasterAddr:   cfg.MasterAddr,
		Secret:       cfg.Secret,
		HeartbeatSec: cfg.HeartbeatSec,
		TelemetrySec: cfg.TelemetrySec,
		OfflineQueue: cfg.OfflineQueue,
	}
}

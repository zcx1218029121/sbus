package initialize

import (
	"context"
	"errors"
	"strings"

	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/north"
	"trcb/logger"
)

var northLog = logger.WithField("North🧭", "装配")

// northSwitch 北向通道的稳定门面：引擎持有它的接收通道，
// 配置变更时只替换内部的通道实现。
var northSwitch *north.Switchable

// BranchChannel 创建北向通道门面并应用配置。
//
// 配置以数据库为准；库里没有时用 config.toml 播种一次。
func BranchChannel() {
	northSwitch = north.NewSwitchable(32)
	global.BranchChannel = northSwitch

	// 供接口层调用：改完配置即时生效
	global.ApplyNorthConfig = ApplyNorthConfig

	cfg := loadNorthConfig()
	if err := ApplyNorthConfig(cfg); err != nil {
		northLog.Errorf("北向连接层未启动: %v", err)
	}
}

// loadNorthConfig 读库里的北向配置；没有则从 config.toml 播种。
func loadNorthConfig() conf.North {
	fallback := northFromTOML()

	if global.GVA_CFGSTORE == nil {
		return fallback
	}

	nc, err := global.GVA_CFGSTORE.NorthConfig()
	if err == nil {
		return conf.North{
			Type:         nc.Type,
			CallBack:     nc.CallBack,
			Broker:       nc.Broker,
			Username:     nc.Username,
			Password:     nc.Password,
			ReportTopic:  nc.ReportTopic,
			SendTopic:    nc.SendTopic,
			ReceiveTopic: nc.ReceiveTopic,
			ClientID:     nc.ClientID,
		}
	}
	if !errors.Is(err, cfgsql.ErrNorthConfigNotFound) {
		northLog.Errorf("读取北向配置失败，改用 config.toml: %v", err)
		return fallback
	}

	if err := saveNorthConfig(fallback); err != nil {
		northLog.Errorf("播种北向配置失败: %v", err)
	} else {
		northLog.Infof("北向配置已从 config.toml 播种到数据库")
	}
	return fallback
}

// northFromTOML 把旧的三处配置（BranchMannager.Type / CallBack / Mqtt）归一。
func northFromTOML() conf.North {
	c := global.GVA_CONFIG
	typ := "http"
	if c.BranchMannager.Type == 0 {
		typ = "mqtt"
	}
	return conf.North{
		Type:         typ,
		CallBack:     c.CallBack,
		Broker:       c.Mqtt.Broker,
		Username:     c.Mqtt.Username,
		Password:     c.Mqtt.Password,
		ReportTopic:  c.Mqtt.ReportTopic,
		SendTopic:    c.Mqtt.SendTopic,
		ReceiveTopic: c.Mqtt.ReceiveTopic,
		ClientID:     c.Mqtt.Client,
	}
}

func saveNorthConfig(cfg conf.North) error {
	if global.GVA_CFGSTORE == nil {
		return errors.New("配置库不可用")
	}
	return global.GVA_CFGSTORE.SaveNorthConfig(cfgsql.NorthConfig{
		Type:         cfg.Type,
		CallBack:     cfg.CallBack,
		Broker:       cfg.Broker,
		Username:     cfg.Username,
		Password:     cfg.Password,
		ReportTopic:  cfg.ReportTopic,
		SendTopic:    cfg.SendTopic,
		ReceiveTopic: cfg.ReceiveTopic,
		ClientID:     cfg.ClientID,
	})
}

// ApplyNorthConfig 应用北向配置：关闭旧连接，按新配置重建。
func ApplyNorthConfig(cfg conf.North) error {
	if err := north.ValidateConfig(cfg); err != nil {
		return err
	}
	if northSwitch == nil {
		return errors.New("北向通道未初始化")
	}

	// 先拆旧的
	if old := global.GetNorth(); old != nil {
		_ = old.Close()
		global.SetNorth(nil)
	}

	typ := strings.ToLower(strings.TrimSpace(cfg.Type))
	if typ == "" {
		typ = "http"
	}

	ch := north.NewChannel(cfg.SendTopic, cfg.ReportTopic, northSwitch.Recv())

	var link north.Link
	switch typ {
	case "mqtt":
		link = north.NewMQTTLink(conf.Mqtt{
			Broker:       cfg.Broker,
			Username:     cfg.Username,
			Password:     cfg.Password,
			ReportTopic:  cfg.ReportTopic,
			SendTopic:    cfg.SendTopic,
			ReceiveTopic: cfg.ReceiveTopic,
			Client:       cfg.ClientID,
		}, northSwitch.Inbound)
	default:
		link = north.NewHTTPLink(cfg.CallBack)
	}

	gw := north.NewGateway(link, 512)
	ch.SetGateway(gw)
	if err := gw.Start(context.Background()); err != nil {
		return err
	}

	northSwitch.Set(ch)
	global.SetNorth(gw)
	northLog.Infof("北向连接层已就绪：传输=%s", typ)
	return nil
}

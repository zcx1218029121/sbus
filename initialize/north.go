package initialize

import (
	"context"
	"errors"
	"strings"
	"trcb"

	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/app/ingress"
	"trcb/internal/app/uplink"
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

	// 主题适配规则：新平台只需在页面加一条规则，不用改代码
	ing, outAd, subs := loadTopics(cfg.ReceiveTopic)

	// 入站：传输层把原始字节交过来，由 app 层理解成标准任务
	onInbound := func(topic string, payload []byte) {
		if ing == nil {
			return
		}
		mb, ok, err := ing.Accept(topic, payload)
		if err != nil {
			northLog.Errorf("北向报文适配失败 topic=%s: %v（原文前 200 字节: %.200s）", topic, err, payload)
			return
		}
		if !ok {
			// 脚本可以自行处理（例如直接 runJob 触发一段控制），不生成任务
			northLog.Debugf("北向报文未生成任务 topic=%s", topic)
			return
		}
		northSwitch.Exec(mb)
	}

	ch := north.NewChannel(cfg.SendTopic, cfg.ReportTopic, northSwitch.Recv(), outAd)

	var link north.Link
	switch typ {
	case "tcp":
		// 裸 TCP：只负责连接，分帧与解析挂在 codec 上。
		// ReceiveTopic 在这里当"逻辑通道名"用，入站规则按它匹配。
		tcpLink, err := north.NewTCPLink(cfg.TCPAddr, cfg.ReceiveTopic, cfg.TCPCodec, onInbound)
		if err != nil {
			return err
		}
		link = tcpLink
	case "mqtt":
		link = north.NewMQTTLink(conf.Mqtt{
			Broker:       cfg.Broker,
			Username:     cfg.Username,
			Password:     cfg.Password,
			ReportTopic:  cfg.ReportTopic,
			SendTopic:    cfg.SendTopic,
			ReceiveTopic: cfg.ReceiveTopic,
			Client:       cfg.ClientID,
		}, subs, onInbound)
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

// loadTopics 读取主题适配规则，构建适配器与订阅列表。
//
// 没配任何入站规则时，退回 config.toml 里的 ReceiveTopic（旧行为）。
func loadTopics(defaultReceive string) (*ingress.Ingress, *uplink.OutRules, []string) {
	emptyIn := ingress.New(nil)

	if global.GVA_CFGSTORE == nil {
		if defaultReceive == "" {
			return nil, nil, nil
		}
		return emptyIn, nil, []string{defaultReceive}
	}

	rows, err := global.GVA_CFGSTORE.NorthTopics()
	if err != nil {
		northLog.Errorf("读取主题适配规则失败: %v", err)
	}

	var inRules []ingress.Rule
	var outRules []uplink.OutRule
	for _, r := range rows {
		if r.Direction == cfgsql.TopicIn {
			inRules = append(inRules, ingress.Rule{Topic: r.Topic, Script: r.Script, Enabled: r.Enabled})
		} else {
			outRules = append(outRules, uplink.OutRule{Topic: r.Topic, Script: r.Script, Enabled: r.Enabled})
		}
	}

	if len(inRules) == 0 && len(outRules) == 0 {
		if defaultReceive == "" {
			return nil, nil, nil
		}
		return emptyIn, nil, []string{defaultReceive}
	}

	ing := ingress.New(inRules)
	subs := ing.Topics()
	if len(subs) == 0 && defaultReceive != "" {
		subs = []string{defaultReceive}
	}

	northLog.Infof("主题适配已加载：入站 %d 条（订阅 %d 个主题），出站 %d 条",
		len(inRules), len(subs), len(outRules))
	return ing, uplink.NewOutRules(outRules), subs
}

// branchSink 把北向通道适配成上行数据面的通道端口。
//
// uplink.Sink 只要求"把这条报文发出去"，至于底层是 MQTT、HTTP 还是总线，
// 由 north.Channel 决定。装配层负责这层粘合，app 层不感知传输。
type branchSink struct{ ch trcb.BranchChannel }

func (s branchSink) Name() string { return "north" }

func (s branchSink) Send(_ context.Context, topic string, payload []byte) error {
	if s.ch == nil {
		return uplink.ErrNoSink
	}
	if topic != "" {
		if tp, ok := s.ch.(interface {
			PublishTo(string, []byte) error
		}); ok {
			return tp.PublishTo(topic, payload)
		}
	}
	return s.ch.Publish(payload)
}

// NorthSink 当前北向通道作为上报通道。
func NorthSink() uplink.Sink {
	return branchSink{ch: global.BranchChannel}
}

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
	"trcb/internal/seam"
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

	// 入站处理放到独立 worker，串行执行。
	//
	// 为什么不直接在链路的读回调里处理：适配脚本可能调用 runJobWait 等
	// 执行结果（请求/应答型协议要拿到结果才能回帧），阻塞在那里会把
	// 整条连接的读循环卡住。串行 worker 保证帧顺序，又不堵读循环。
	handleInbound := func(topic string, payload []byte) {
		if ing == nil {
			return
		}
		mb, ok, err := ing.Accept(topic, payload)
		if err != nil {
			northLog.Errorf("北向报文适配失败 topic=%s: %v（原文前 200 字节: %.200s）", topic, err, payload)
			return
		}
		if !ok {
			// 脚本可以自行处理（例如 runJob 触发一段控制），不生成任务
			northLog.Debugf("北向报文未生成任务 topic=%s", topic)
			return
		}
		northSwitch.Exec(mb)
	}

	onInbound := startInboundWorker(handleInbound)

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
		// 会话跟着连接走：新连接全新会话，断开即丢弃（不留鉴权残留）
		tcpLink.OnConnect = func(remote string) {
			seam.OpenSession(cfg.TCPAddr, remote)
			northLog.Infof("北向 TCP 已连接 %s → %s，会话已重建", remote, cfg.TCPAddr)
		}
		tcpLink.OnDisconnect = func() {
			seam.CloseSession()
			northLog.Infof("北向 TCP 已断开，会话已清除")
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
	initSendHook()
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

	gid := ""
	if global.GVA_CONFIG != nil {
		gid = global.GVA_CONFIG.Local.Number
	}
	ing := ingress.NewWithGid(inRules, gid)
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

// inboundMsg 一条待处理的入站报文。
type inboundMsg struct {
	topic   string
	payload []byte
}

// inboundCancel 上一次入站 worker 的取消函数。
//
// 北向配置热切换会重建通道，旧 worker 必须停掉，否则每改一次配置就多一个协程。
var inboundCancel context.CancelFunc

// startInboundWorker 启动串行入站 worker，返回给链路用的投递函数。
func startInboundWorker(handle func(topic string, payload []byte)) func(topic string, payload []byte) {
	if inboundCancel != nil {
		inboundCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	inboundCancel = cancel

	queue := make(chan inboundMsg, 256)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-queue:
				handle(m.topic, m.payload)
			}
		}
	}()

	return func(topic string, payload []byte) {
		select {
		case <-ctx.Done():
		case queue <- inboundMsg{topic: topic, payload: payload}:
		default:
			northLog.Warnf("入站队列已满，丢弃报文 topic=%s", topic)
		}
	}
}

// initSendHook 给接缝装发送能力。
//
// 握手/心跳这类协议必须在接缝当场回（平台问"你是谁"，回设备编码），
// 走任务编排太重。闭包里读全局通道，热切换后仍指向当前通道。
func initSendHook() {
	seam.SetSender(func(topic string, payload []byte) error {
		ch := global.BranchChannel
		if ch == nil {
			return errors.New("北向通道未就绪")
		}
		if topic != "" {
			if tp, ok := ch.(interface {
				PublishTo(string, []byte) error
			}); ok {
				return tp.PublishTo(topic, payload)
			}
		}
		return ch.Publish(payload)
	})
}

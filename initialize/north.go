package initialize

import (
	"context"
	"errors"
	"trcb"

	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/app/ingress"
	"trcb/internal/app/uplink"
	"trcb/internal/north"
	"trcb/internal/seam"
	"trcb/logger"
	"trcb/model"
)

var northLog = logger.WithField("North🧭", "装配")

// northSwitch 北向通道的稳定门面：引擎持有它的接收通道，
// 配置变更时只替换内部的通道实现。
var northFan *fanout

// northCancel 上一次装配的入站 worker 取消函数
var northCancels []context.CancelFunc

// BranchChannel 创建北向通道门面并应用配置。
//
// 配置以数据库为准；库里没有时用 config.toml 播种一次。
func BranchChannel() {
	global.ReloadNorthChannels = ReloadNorthChannels
	global.NorthStats = func() map[string]any {
		if northFan == nil {
			return map[string]any{"enabled": false}
		}
		return northFan.aggregateStats()
	}
	global.NorthChannelStats = func(name string) (map[string]any, bool) {
		if northFan == nil {
			return nil, false
		}
		return northFan.statsOf(name)
	}
	northFan = newFanout(make(chan *model.MainBranch, 8))

	channels, err := loadChannels()
	if err != nil {
		northLog.Errorf("读取北向通道失败: %v", err)
		return
	}
	if err := ApplyNorthChannels(channels); err != nil {
		northLog.Errorf("北向通道装配失败: %v", err)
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
// ApplyNorthConfig 更新默认通道（保留旧的单通道接口）。
func ApplyNorthConfig(cfg conf.North) error {
	if err := north.ValidateConfig(cfg); err != nil {
		return err
	}
	if global.GVA_CFGSTORE == nil {
		return errors.New("配置库不可用")
	}

	channels, err := loadChannels()
	if err != nil {
		return err
	}

	c := channelFromConf("default", cfg)
	if err := mergeIntoStore(c); err != nil {
		return err
	}
	for i := range channels {
		if channels[i].Name == "default" {
			channels[i] = c
		}
	}
	// 库里可能还没有 default 通道
	found := false
	for _, x := range channels {
		if x.Name == "default" {
			found = true
		}
	}
	if !found {
		channels = append(channels, c)
	}

	return ApplyNorthChannels(channels)
}

// ApplyNorthChannels 按通道列表重建全部北向连接。
func ApplyNorthChannels(channels []cfgsql.NorthChannel) error {
	if northFan == nil {
		return errors.New("北向未初始化")
	}

	rows, err := allRules()
	if err != nil {
		return err
	}

	gid := ""
	if global.GVA_CONFIG != nil {
		gid = global.GVA_CONFIG.Local.Number
	}

	// 先拆旧的
	for _, cancel := range northCancels {
		cancel()
	}
	northCancels = nil
	for _, rt := range northFan.snapshot() {
		rt.close()
	}
	northFan.set(nil)

	var runs []*appRuntime
	for _, c := range channels {
		if !c.Enabled {
			continue
		}
		// 配置不完整的通道跳过并明确报出来，不要带病启动
		if err := north.ValidateConfig(channelConf(c)); err != nil {
			northLog.Errorf("通道 %s 配置无效，已跳过: %v", c.Name, err)
			continue
		}
		rt, err := buildChannel(c, rows, gid, northFan)
		if err != nil {
			northLog.Errorf("通道 %s 装配失败: %v", c.Name, err)
			continue
		}
		runs = append(runs, rt)
		northFan.set(append(northFan.snapshot(), rt))
		northLog.Infof("北向通道已就绪：%s 传输=%s", c.Name, c.Type)
	}

	global.SetNorth(nil)
	global.BranchChannel = northFan
	initSendHook()

	if len(runs) == 0 {
		northLog.Warnf("没有启用的北向通道，上报将无处可去")
	}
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
func startInboundWorker(handle func(topic string, payload []byte)) (func(topic string, payload []byte), context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	northCancels = append(northCancels, cancel)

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

	deliver := func(topic string, payload []byte) {
		select {
		case <-ctx.Done():
		case queue <- inboundMsg{topic: topic, payload: payload}:
		default:
			northLog.Warnf("入站队列已满，丢弃报文 topic=%s", topic)
		}
	}
	return deliver, cancel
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

// ---- 通道装载与持久化 ----

// loadChannels 读取通道列表；库里为空时从旧的单通道配置播种一条 default。
func loadChannels() ([]cfgsql.NorthChannel, error) {
	if global.GVA_CFGSTORE == nil {
		return []cfgsql.NorthChannel{channelFromConf("default", northFromTOML())}, nil
	}

	rows, err := global.GVA_CFGSTORE.NorthChannels()
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		return rows, nil
	}

	// 迁移：把旧的单通道配置变成 default 通道
	seed := channelFromConf("default", loadNorthConfig())
	seed.Enabled = true
	saved, err := global.GVA_CFGSTORE.SaveNorthChannel(seed)
	if err != nil {
		return nil, err
	}
	northLog.Infof("北向通道已从旧配置播种：default")
	return []cfgsql.NorthChannel{saved}, nil
}

// channelFromConf 把单通道配置转成通道记录。
func channelFromConf(name string, c conf.North) cfgsql.NorthChannel {
	return cfgsql.NorthChannel{
		Name:         name,
		Enabled:      true,
		Type:         c.Type,
		TCPAddr:      c.TCPAddr,
		TCPCodec:     c.TCPCodec,
		CallBack:     c.CallBack,
		Broker:       c.Broker,
		Username:     c.Username,
		Password:     c.Password,
		ReportTopic:  c.ReportTopic,
		SendTopic:    c.SendTopic,
		ReceiveTopic: c.ReceiveTopic,
		ClientID:     c.ClientID,
	}
}

// mergeIntoStore 写入通道（同名覆盖）。
func mergeIntoStore(c cfgsql.NorthChannel) error {
	if global.GVA_CFGSTORE == nil {
		return errors.New("配置库不可用")
	}
	_, err := global.GVA_CFGSTORE.SaveNorthChannel(c)
	return err
}

// allRules 全部规则。通道装配时按 Channel 字段过滤。
func allRules() ([]cfgsql.NorthTopic, error) {
	if global.GVA_CFGSTORE == nil {
		return nil, nil
	}
	return global.GVA_CFGSTORE.NorthTopics()
}

// ReloadNorthChannels 重新读取通道并重建（供接口层调用）。
func ReloadNorthChannels() error {
	channels, err := loadChannels()
	if err != nil {
		return err
	}
	return ApplyNorthChannels(channels)
}

// channelConf 通道记录 → 校验用的单通道配置。
func channelConf(c cfgsql.NorthChannel) conf.North {
	return conf.North{
		Type: c.Type, TCPAddr: c.TCPAddr, TCPCodec: c.TCPCodec, CallBack: c.CallBack,
		Broker: c.Broker, Username: c.Username, Password: c.Password,
		ReportTopic: c.ReportTopic, SendTopic: c.SendTopic,
		ReceiveTopic: c.ReceiveTopic, ClientID: c.ClientID,
	}
}

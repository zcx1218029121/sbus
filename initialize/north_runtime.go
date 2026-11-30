package initialize

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"trcb"
	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/app/ingress"
	"trcb/internal/app/uplink"
	"trcb/internal/north"
	"trcb/internal/seam"
	"trcb/model"

	"github.com/gin-gonic/gin"
)

// appRuntime 一个北向上报应用（app）。
//
// app = 连接 + codec + handler + 自己的定时捞取脚本。
// 上报是 app 的固有行为，不走流程引擎。
//
// 每条通道自己有：传输、入站规则、出站规则、会话、发送入口。
// 平台之间报文格式不同、会话状态也不同，必须隔离。
type appRuntime struct {
	cfg cfgsql.NorthChannel

	ing *ingress.Ingress
	out *uplink.OutRules
	ch  *north.Channel
	gw  *north.Gateway
	lnk north.Link

	mu      sync.RWMutex
	session *seam.Session

	// cancels 本通道的入站 worker 取消函数
	cancels []context.CancelFunc
}

// env 当前通道的脚本环境（发送目标 + 会话）。
func (rt *appRuntime) env() seam.Env {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return seam.Env{Session: rt.session, Sender: rt.send}
}

// send 发到本通道。多通道时回帧必须回到来源通道。
func (rt *appRuntime) send(topic string, payload []byte) error {
	if rt.ch == nil {
		return errors.New("通道未就绪: " + rt.cfg.Name)
	}
	if topic != "" {
		return rt.ch.PublishTo(topic, payload)
	}
	return rt.ch.Publish(payload)
}

func (rt *appRuntime) setSession(s *seam.Session) {
	rt.mu.Lock()
	rt.session = s
	rt.mu.Unlock()
	rt.ing.SetEnv(rt.env())
}

func (rt *appRuntime) close() {
	for _, c := range rt.cancels {
		c()
	}
	if rt.gw != nil {
		_ = rt.gw.Close()
	}
	if rt.lnk != nil {
		_ = rt.lnk.Close(context.Background())
	}
}

// fanout 同时向所有启用的通道上报。
//
// 它实现 trcb.BranchChannel：上报/通知发到每条通道，命令仍进同一个引擎。
type fanout struct {
	recv chan *model.MainBranch

	mu   sync.RWMutex
	runs []*appRuntime
}

func newFanout(recv chan *model.MainBranch) *fanout {
	return &fanout{recv: recv}
}

func (f *fanout) set(runs []*appRuntime) {
	f.mu.Lock()
	f.runs = runs
	f.mu.Unlock()
}

func (f *fanout) snapshot() []*appRuntime {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return append([]*appRuntime(nil), f.runs...)
}

// Publish 上报数据：每条通道各发一份。
func (f *fanout) Publish(res any) error {
	raw, ok := res.([]byte)
	if !ok {
		b, err := json.Marshal(res)
		if err != nil {
			return err
		}
		raw = b
	}
	return f.broadcast("", raw)
}

// Notice 分支通知：同样发到每条通道。
func (f *fanout) Notice(payload []byte) error { return f.broadcast("", payload) }

// PublishTo 指定主题发到每条通道。
func (f *fanout) PublishTo(topic string, payload []byte) error {
	return f.broadcast(topic, payload)
}

func (f *fanout) broadcast(topic string, payload []byte) error {
	var firstErr error
	n := 0
	for _, rt := range f.snapshot() {
		if err := rt.send(topic, payload); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		n++
	}
	if n == 0 && firstErr == nil {
		return errors.New("没有可用的上报通道")
	}
	return firstErr
}

func (f *fanout) ReciveChan() chan *model.MainBranch { return f.recv }

// Mount HTTP 回调入口：平台把任务 POST 过来。
//
// 多通道下 HTTP 通道各自有回调地址，但任务只进一个引擎，
// 所以这里直接解析标准报文交给引擎。
func (f *fanout) Mount(ctx *gin.Context) {
	var mb model.MainBranch
	if err := ctx.BindJSON(&mb); err != nil {
		ctx.JSON(400, gin.H{"code": 400, "msg": "请求体解析失败: " + err.Error()})
		return
	}
	f.Exec(&mb)
	ctx.JSON(200, gin.H{"code": 200, "msg": "操作成功"})
}

func (f *fanout) Exec(mb *model.MainBranch) {
	if mb == nil {
		return
	}
	select {
	case f.recv <- mb:
	default:
		northLog.Warnf("命令队列已满，丢弃 seq=%s", mb.Seq)
	}
}

// rulesFor 取生效于某条通道的规则（Channel 为空表示对所有通道生效）。
func rulesFor(rows []cfgsql.NorthTopic, channel string, dir string) (in []ingress.Rule, out []uplink.OutRule) {
	for _, r := range rows {
		if r.Direction != dir {
			continue
		}
		if r.Channel != "" && r.Channel != channel {
			continue
		}
		if dir == cfgsql.TopicIn {
			in = append(in, ingress.Rule{Topic: r.Topic, Script: r.Script, Enabled: r.Enabled})
		} else {
			out = append(out, uplink.OutRule{Topic: r.Topic, Script: r.Script, Enabled: r.Enabled})
		}
	}
	return in, out
}

// buildChannel 构建一条通道的传输与适配，并接上入站 worker。
func buildChannel(c cfgsql.NorthChannel, rows []cfgsql.NorthTopic, gid string, fan *fanout) (*appRuntime, error) {
	rt := &appRuntime{cfg: c}

	inRules, _ := rulesFor(rows, c.Name, cfgsql.TopicIn)
	_, outRules := rulesFor(rows, c.Name, cfgsql.TopicOut)
	rt.out = uplink.NewOutRules(outRules)

	ing := ingress.NewWithGid(inRules, gid)
	ing.SetEnv(rt.env())
	rt.ing = ing

	// 入站 worker：脚本可能等待任务结果，不能堵链路读循环
	rt.ch = north.NewChannel(c.ReportTopic, c.ReportTopic, nil, rt.out)
	handle := func(topic string, payload []byte) {
		ing.SetEnv(rt.env())
		mb, ok, err := ing.Accept(topic, payload)
		if err != nil {
			northLog.Errorf("[%s] 报文适配失败 topic=%s: %v（原文前 200 字节: %.200s）", c.Name, topic, err, payload)
			return
		}
		if !ok {
			northLog.Debugf("[%s] 报文未生成任务 topic=%s", c.Name, topic)
			return
		}
		fan.Exec(mb)
	}

	var link north.Link
	switch strings.ToLower(strings.TrimSpace(c.Type)) {
	case "tcp":
		deliver, cancel := startInboundWorker(handle)
		rt.cancels = append(rt.cancels, cancel)
		tl, err := north.NewTCPLink(c.TCPAddr, c.ReceiveTopic, c.TCPCodec, deliver)
		if err != nil {
			return nil, err
		}
		tl.OnConnect = func(remote string) {
			rt.setSession(seam.NewSession(c.Name+"/"+remote, remote))
			northLog.Infof("[%s] TCP 已连接 %s", c.Name, remote)
		}
		tl.OnDisconnect = func() {
			rt.setSession(nil)
			northLog.Infof("[%s] TCP 已断开", c.Name)
		}
		link = tl
	case "iec104":
		// 装置侧：本机作为 104 服务端，等电网主站来召唤
		link = startIEC104Link(c, rt, handle)
		rt.setSession(seam.NewSession(c.Name, c.TCPAddr))
	case "mqtt":
		deliver, cancel := startInboundWorker(handle)
		rt.cancels = append(rt.cancels, cancel)
		link = north.NewMQTTLink(conf.Mqtt{
			Broker: c.Broker, Username: c.Username, Password: c.Password,
			ReportTopic: c.ReportTopic, SendTopic: c.SendTopic,
			ReceiveTopic: c.ReceiveTopic, Client: c.ClientID,
		}, ing.Topics(), deliver)
		rt.setSession(seam.NewSession(c.Name, "mqtt"))
	default:
		link = north.NewHTTPLink(c.CallBack)
		rt.setSession(seam.NewSession(c.Name, "http"))
	}
	rt.lnk = link

	// app 自己的定时脚本：不走流程引擎，就是一个 ticker 跑它的捞取脚本
	if c.ReportIntervalSec > 0 {
		stop := startAppReportLoop(fan, c.Name, time.Duration(c.ReportIntervalSec)*time.Second)
		rt.cancels = append(rt.cancels, stop)
	}

	rt.ch = north.NewChannel(c.ReportTopic, c.ReportTopic, fan.recv, rt.out)
	gw := north.NewGateway(link, 512)
	rt.ch.SetGateway(gw)
	if err := gw.Start(context.Background()); err != nil {
		return nil, err
	}
	rt.gw = gw
	return rt, nil
}

// stats 本通道的连接状态与投递计数。
func (rt *appRuntime) stats() map[string]any {
	out := map[string]any{
		"name":    rt.cfg.Name,
		"enabled": rt.cfg.Enabled,
	}
	if rt.gw != nil {
		st := rt.gw.Stats()
		out["link"] = st.Link
		out["state"] = st.State
		out["queued"] = st.Queued
		out["sent"] = st.Sent
		out["failed"] = st.Failed
		out["dropped"] = st.Dropped
	}
	return out
}

// statsOf 按通道名取统计，供接口层使用。
func (f *fanout) statsOf(name string) (map[string]any, bool) {
	for _, rt := range f.snapshot() {
		if rt.cfg.Name == name {
			return rt.stats(), true
		}
	}
	return nil, false
}

// startIEC104Link 起一条 104 装置侧通道，并把入站 worker 挂上。
func startIEC104Link(c cfgsql.NorthChannel, rt *appRuntime, handle func(topic string, payload []byte)) north.Link {
	deliver, cancel := startInboundWorker(handle)
	rt.cancels = append(rt.cancels, cancel)
	return north.NewIEC104Link(c.TCPAddr, c.ReceiveTopic, deliver)
}

// report 按通道分别组装并上报。
//
// 通道自带脚本就用它的脚本从原始采集值组装；没带的通道统一用全局组装。
// 这样"一条通道 + 一段脚本"就是对接一个平台的完整应用，互不影响。
func (f *fanout) report(models []*trcb.Model,
	globalAssemble func([]*trcb.Model) ([]uplink.Out, error)) error {

	gid := ""
	if global.GVA_CONFIG != nil {
		gid = global.GVA_CONFIG.Local.Number
	}

	var firstErr error
	var plain []*appRuntime // 没自带脚本的通道

	for _, rt := range f.snapshot() {
		if rt.cfg.ReportScript == "" {
			plain = append(plain, rt)
			continue
		}
		msgs, err := uplink.Assemble(rt.cfg.ReportScript, models, gid)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("通道 %s 组装失败: %w", rt.cfg.Name, err)
			}
			continue
		}
		for _, m := range msgs {
			if err := rt.send(m.Topic, m.Payload); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}

	if len(plain) == 0 || globalAssemble == nil {
		return firstErr
	}

	msgs, err := globalAssemble(models)
	if err != nil {
		if firstErr == nil {
			firstErr = err
		}
		return firstErr
	}
	for _, rt := range plain {
		for _, m := range msgs {
			if err := rt.send(m.Topic, m.Payload); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// reportOne 只向一条通道上报（这条通道自己的定时任务调用）。
//
// 这是"app 的上报"：通道带脚本就用它的脚本从原始采集值捞报文，
// 没带就用全局组装策略。无论哪种，都只发给这一条通道。
func (f *fanout) reportOne(name string, globalAssemble func([]*trcb.Model) ([]uplink.Out, error)) error {
	var rt *appRuntime
	for _, r := range f.snapshot() {
		if r.cfg.Name == name {
			rt = r
			break
		}
	}
	if rt == nil {
		return fmt.Errorf("通道 %q 不存在或未启用", name)
	}

	gid := ""
	if global.GVA_CONFIG != nil {
		gid = global.GVA_CONFIG.Local.Number
	}

	var msgs []uplink.Out
	var err error
	if rt.cfg.ReportScript != "" {
		msgs, err = uplink.Assemble(rt.cfg.ReportScript, f.models(), gid)
	} else if globalAssemble != nil {
		msgs, err = globalAssemble(f.models())
	}
	if err != nil {
		return err
	}

	for _, m := range msgs {
		if err := rt.send(m.Topic, m.Payload); err != nil {
			return err
		}
	}
	return nil
}

// models 当前采集快照。
func (f *fanout) models() []*trcb.Model {
	if global.GVA_STORE == nil {
		return nil
	}
	return global.GVA_STORE.All()
}

// startAppReportLoop 启动一条 app 的定时上报。
//
// 这是 app 自己的"定时捞取脚本"：ticker 到点就跑它自己的脚本，
// 不经过流程引擎——上报就是这条 app 的固有行为，不需要变成一次任务。
func startAppReportLoop(f *fanout, name string, interval time.Duration) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := f.reportAppOnly(name); err != nil {
					northLog.Errorf("[%s] 定时上报失败: %v", name, err)
				}
			}
		}
	}()
	return cancel
}

// reportAppOnly 用 app 自己的脚本组装并发送一次。
func (f *fanout) reportAppOnly(name string) error {
	var rt *appRuntime
	for _, r := range f.snapshot() {
		if r.cfg.Name == name {
			rt = r
			break
		}
	}
	if rt == nil {
		return fmt.Errorf("app %q 不存在或未启用", name)
	}

	gid := ""
	if global.GVA_CONFIG != nil {
		gid = global.GVA_CONFIG.Local.Number
	}

	var (
		msgs []uplink.Out
		err  error
	)
	if rt.cfg.ReportScript != "" {
		msgs, err = uplink.Assemble(rt.cfg.ReportScript, f.models(), gid)
	} else {
		msgs, err = uplink.Assemble("", f.models(), gid)
	}
	if err != nil {
		return err
	}
	for _, m := range msgs {
		if err := rt.send(m.Topic, m.Payload); err != nil {
			return err
		}
	}
	return nil
}

// aggregateStats 全部在跑应用的合计统计。
func (f *fanout) aggregateStats() map[string]any {
	out := map[string]any{
		"enabled": false,
		"link":    "multi",
		"state":   "offline",
	}
	runs := f.snapshot()
	if len(runs) == 0 {
		return out
	}

	out["enabled"] = true
	var sent, failed, dropped, queued uint64
	online := 0
	for _, rt := range runs {
		st := rt.stats()
		if st["state"] == "online" {
			online++
		}
		sent += toU64(st["sent"])
		failed += toU64(st["failed"])
		dropped += toU64(st["dropped"])
		queued += toU64(st["queued"])
	}
	out["sent"] = sent
	out["failed"] = failed
	out["dropped"] = dropped
	out["queued"] = queued
	if online > 0 {
		out["state"] = "online"
	}
	out["apps"] = len(runs)
	out["online"] = online
	return out
}

func toU64(v any) uint64 {
	switch x := v.(type) {
	case uint64:
		return x
	case int:
		return uint64(x)
	case int64:
		return uint64(x)
	}
	return 0
}

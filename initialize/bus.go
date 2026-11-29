package initialize

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"trcb"
	"trcb/global"
	"trcb/internal/branch"
	"trcb/internal/bus"
	"trcb/internal/domain"
	"trcb/logger"
)

var busLog = logger.WithField("Bus🚌", "装配")

// Bus 按配置装配总线。
//
//   - master：起 hub，接收 slave 连接；把 slave 上报的 telemetry 写进本地
//     状态存储，交给既有的北向上报循环统一上送。
//   - slave：只做南向。起 agent 出站连 master，把本地采集结果按周期上报，
//     并执行 master 派发的 Lua 步骤。
//   - standalone：什么都不做，保持旧行为。
func Bus(ctx context.Context) {
	if global.GVA_CONFIG == nil {
		busLog.Warnf("配置未加载，总线不启动")
		return
	}
	cfg := global.GVA_CONFIG.Bus

	role := bus.Role(cfg.Role)
	if role == "" {
		role = bus.RoleStandalone
	}
	if role == bus.RoleStandalone {
		busLog.Infof("总线未启用（role=standalone）")
		return
	}

	// fail-closed：开总线就必须配密钥。空密钥意味着局域网内任何人都能
	// 冒充从机接入并下发 dispatch（执行任意 Lua）。
	// 这里不 panic —— 边缘设备不该因为配置疏漏连采集都停掉；
	// 但不启动总线，并在日志里说明清楚。
	if strings.TrimSpace(cfg.Secret) == "" {
		busLog.Errorf("总线未启动：role=%s 但 Bus.Secret 为空。请在 config.toml 的 [Bus] 配置 Secret 后重启", role)
		return
	}

	nodeID := domain.NodeID(cfg.NodeID)
	if nodeID == "" && global.GVA_CONFIG != nil {
		nodeID = domain.NodeID(global.GVA_CONFIG.Local.Number)
	}

	opt := bus.Options{
		Role:         role,
		NodeID:       nodeID,
		MasterAddr:   cfg.MasterAddr,
		Secret:       cfg.Secret,
		HeartbeatSec: cfg.HeartbeatSec,
	}

	switch role {
	case bus.RoleMaster:
		h := bus.NewHub(opt)
		global.GVA_BUS = h
		if err := h.Start(ctx); err != nil {
			busLog.Errorf("master 启动失败: %v", err)
			return
		}
		go consumeFromSlaves(ctx, h)

	case bus.RoleSlave:
		a := bus.NewAgent(opt)
		a.SetInventory(inventoryFunc())
		global.GVA_BUS = a
		if err := a.Start(ctx); err != nil {
			busLog.Errorf("slave 启动失败: %v", err)
			return
		}
		go handleDispatch(ctx, a)
		pump := newTelemetryPump(a, cfg.TelemetrySec, cfg.OfflineQueue)
		// 一握手成功就补发离线队列，并重置去重状态：
		// master 可能重启过（状态存储是空的），这时必须重发当前全量快照，
		// 否则要等到下一次取值变化看板才有数据。
		a.SetOnConnect(func() {
			pump.resetLast()
			pump.flush(ctx)
		})
		go pump.run(ctx)

	default:
		busLog.Errorf("未知的 Bus.Role=%q，总线不启动", cfg.Role)
	}
}

// inventoryFunc 上报本节点持有的模型清单，master 据此建路由表。
func inventoryFunc() func() []domain.InventoryItem {
	return func() []domain.InventoryItem {
		if global.GVA_CFGSTORE == nil {
			return nil
		}
		models, err := global.GVA_CFGSTORE.Models()
		if err != nil {
			return nil
		}
		items := make([]domain.InventoryItem, 0, len(models))
		for id, m := range models {
			items = append(items, domain.InventoryItem{
				ModelID: id,
				Name:    m.Name,
				Points:  len(m.Points),
				Enabled: true,
			})
		}
		return items
	}
}

// consumeFromSlaves master 侧：把 telemetry 写进本地状态存储。
//
// 这样既有的北向上报循环（ReportPoint / ReportOnChange）无需改动，
// slave 的数据与 master 自己的数据在同一条上报路径上。
func consumeFromSlaves(ctx context.Context, h *bus.Hub) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-h.Messages():
			switch m.Kind {
			case domain.KindTelemetry:
				var tp domain.TelemetryPayload
				if err := json.Unmarshal(m.Payload, &tp); err != nil {
					busLog.Errorf("telemetry 解析失败: %v", err)
					continue
				}
				applyTelemetry(tp)
			case domain.KindResult:
				busLog.Infof("来自 %s 的步骤结果", m.From)
			}
		}
	}
}

// applyTelemetry 把 slave 上报的数据写入本地状态存储。
func applyTelemetry(tp domain.TelemetryPayload) {
	pts := make([]trcb.Point, 0, len(tp.Points))
	for _, p := range tp.Points {
		pts = append(pts, trcb.Point{
			ID:       p.ID,
			Name:     p.Name,
			Des:      p.Des,
			Symbol:   p.Symbol,
			Address:  p.Address,
			Value:    p.Value,
			StrValue: p.StrValue,
			Code:     p.Code,
			Er:       p.Er,
			Type:     trcb.Type(p.Type),
		})
	}
	global.GVA_STORE.Set(&trcb.Model{
		ID:     tp.ModelID,
		Name:   tp.Name,
		Points: pts,
		Status: tp.Status,
	})
}

// handleDispatch slave 侧：执行 master 派发的 Lua 步骤并回 result。
func handleDispatch(ctx context.Context, a *bus.Agent) {
	// 总线场景下步骤一定在本地执行，与 BranchMannager.Type 无关
	exec := branch.NewExecution(0, global.Timeout)

	for {
		select {
		case <-ctx.Done():
			return
		case m := <-a.Messages():
			if m.Kind != domain.KindDispatch {
				continue
			}
			go func(msg domain.Message) {
				var dp domain.DispatchPayload
				if err := json.Unmarshal(msg.Payload, &dp); err != nil {
					busLog.Errorf("dispatch 解析失败: %v", err)
					return
				}

				start := time.Now()
				busLog.Infof("执行派发步骤 from=%s corr=%s", msg.From, msg.CorrID)

				ok, result, stage, err := exec.Exec("", dp.Script, dp.Params)
				busLog.Infof("派发步骤结束 corr=%s ok=%v err=%v 耗时=%s",
					msg.CorrID, ok, err, time.Since(start))

				// 必须原样保留 lua/resp.lua 的契约，否则 resp.go / resp.abort
				// 经过一次总线往返就会退化成普通失败。
				res := domain.ResultPayload{ElapsedMS: time.Since(start).Milliseconds()}
				switch {
				case err != nil:
					if err.Error() == "abort" {
						res.Status = -100
					} else {
						res.Status, res.Msg = -1, err.Error()
					}
				case !ok:
					res.Status, res.Msg = 1, "脚本返回失败"
				case stage >= 0:
					res.Status, res.Stage = -200, stage
				default:
					res.Status = 0
				}
				if result != "" {
					res.Payload = json.RawMessage(result)
				}

				_ = a.Send(ctx, msg.From, busMsg(domain.KindResult, res, msg.CorrID))
			}(m)
		}
	}
}

// telemetryPump slave 侧采集上报，带离线队列。
//
// 断线期间快照进队列（上限 OfflineQueue），重连后按序补发。
// 每条都是"某模型的完整快照"而不是增量，所以丢最旧的不会破坏当前值语义，
// 只是让平台少了一段历史采样。
// Sender 是 pump 唯一需要的能力，抽象出来便于单测。
type Sender interface {
	Send(ctx context.Context, to domain.NodeID, m domain.Message) error
}

type telemetryPump struct {
	sender   Sender
	interval time.Duration

	mu      sync.Mutex
	buf     []domain.Message
	max     int
	dropped uint64
	sent    uint64

	// flushMu 保证同一时刻只有一个冲刷者（tick 与重连回调可能并发）
	flushMu sync.Mutex

	// last 上一次入队的快照，用于跳过没变化的模型
	last map[string][]byte
}

func newTelemetryPump(s Sender, intervalSec, max int) *telemetryPump {
	if intervalSec <= 0 {
		intervalSec = 1
	}
	if max <= 0 {
		max = 256
	}
	return &telemetryPump{
		sender:   s,
		interval: time.Duration(intervalSec) * time.Second,
		max:      max,
		last:     make(map[string][]byte),
	}
}

func (p *telemetryPump) run(ctx context.Context) {
	t := time.NewTicker(p.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.collect()
			p.flush(ctx)
		}
	}
}

// collect 把发生变化的模型快照放进队列。
func (p *telemetryPump) collect() {
	for _, m := range global.GVA_STORE.All() {
		tp := toTelemetry(m)
		raw, err := json.Marshal(tp)
		if err != nil {
			continue
		}
		if prev, ok := p.last[tp.ModelID]; ok && string(prev) == string(raw) {
			continue
		}
		p.push(busMsg(domain.KindTelemetry, tp, ""))
		p.last[tp.ModelID] = raw
	}
}

func (p *telemetryPump) push(m domain.Message) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buf) >= p.max {
		p.buf = p.buf[1:] // 丢最旧的，保最新
		p.dropped++
		if p.dropped%50 == 1 {
			busLog.Warnf("离线队列已丢弃 %d 条旧快照（上限 %d）", p.dropped, p.max)
		}
	}
	p.buf = append(p.buf, m)
}

// flush 尽可能把队列发出去；遇到断线就停下，保留剩余。
func (p *telemetryPump) flush(ctx context.Context) {
	p.flushMu.Lock()
	defer p.flushMu.Unlock()

	for {
		p.mu.Lock()
		if len(p.buf) == 0 {
			p.mu.Unlock()
			return
		}
		m := p.buf[0]
		p.mu.Unlock()

		if err := p.sender.Send(ctx, "", m); err != nil {
			return // 没连上：队列原样保留，等重连
		}

		p.mu.Lock()
		p.buf = p.buf[1:]
		p.sent++
		p.mu.Unlock()
	}
}

// resetLast 清空去重状态，强制下一轮把所有模型的当前快照重新上报。
func (p *telemetryPump) resetLast() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last = make(map[string][]byte)
}

// stats 返回队列深度与累计计数，供日志排查。
func (p *telemetryPump) stats() (queued int, sent, dropped uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.buf), p.sent, p.dropped
}

func toTelemetry(m *trcb.Model) domain.TelemetryPayload {
	tp := domain.TelemetryPayload{
		ModelID: m.ID,
		Name:    m.Name,
		Status:  m.Status,
		Points:  make([]domain.TelemetryPoint, 0, len(m.Points)),
	}
	for _, p := range m.Points {
		tp.Points = append(tp.Points, domain.TelemetryPoint{
			ID: p.ID, Name: p.Name, Des: p.Des, Symbol: p.Symbol,
			Address: p.Address, Value: p.Value, StrValue: p.StrValue,
			Code: p.Code, Er: p.Er, Type: uint(p.Type),
		})
	}
	return tp
}

// busMsg 构造一条带 payload 的消息。
func busMsg(kind domain.Kind, payload any, corr string) domain.Message {
	raw, _ := json.Marshal(payload)
	return domain.Message{
		Kind:    kind,
		CorrID:  corr,
		At:      time.Now(),
		Payload: raw,
	}
}

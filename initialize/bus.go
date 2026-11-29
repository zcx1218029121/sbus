package initialize

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"trcb"
	"trcb/conf"
	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/branch"
	"trcb/internal/bus"
	"trcb/internal/domain"
	"trcb/logger"
)

var busLog = logger.WithField("Bus🚌", "装配")

// Bus 装配总线。配置以数据库为准；库里没有时用 config.toml 播种一次。
func Bus(ctx context.Context) {
	if global.GVA_CONFIG == nil {
		busLog.Warnf("配置未加载，总线不启动")
		return
	}

	// 供接口层调用：配置改完即时生效，不必重启进程
	global.ApplyBusConfig = ApplyBusConfig

	cfg := loadBusConfig()
	if err := ApplyBusConfig(ctx, cfg); err != nil {
		busLog.Errorf("总线未启动: %v", err)
	}
}

// loadBusConfig 读数据库里的总线配置；没有则从 config.toml 播种。
func loadBusConfig() conf.Bus {
	fallback := global.GVA_CONFIG.Bus

	if global.GVA_CFGSTORE == nil {
		return fallback
	}

	bc, err := global.GVA_CFGSTORE.BusConfig()
	if err == nil {
		return conf.Bus{
			Role:         bc.Role,
			NodeID:       bc.NodeID,
			MasterAddr:   bc.MasterAddr,
			Secret:       bc.Secret,
			HeartbeatSec: bc.HeartbeatSec,
			TelemetrySec: bc.TelemetrySec,
			OfflineQueue: bc.OfflineQueue,
		}
	}
	if !errors.Is(err, cfgsql.ErrBusConfigNotFound) {
		busLog.Errorf("读取总线配置失败，改用 config.toml: %v", err)
		return fallback
	}

	// 首次启动：把 config.toml 的 [Bus] 播种进库，之后就以库为准
	if err := saveBusConfig(fallback); err != nil {
		busLog.Errorf("播种总线配置失败: %v", err)
	} else {
		busLog.Infof("总线配置已从 config.toml 播种到数据库")
	}
	return fallback
}

func saveBusConfig(cfg conf.Bus) error {
	if global.GVA_CFGSTORE == nil {
		return errors.New("配置库不可用")
	}
	return global.GVA_CFGSTORE.SaveBusConfig(cfgsql.BusConfig{
		Role:         cfg.Role,
		NodeID:       cfg.NodeID,
		MasterAddr:   cfg.MasterAddr,
		Secret:       cfg.Secret,
		HeartbeatSec: cfg.HeartbeatSec,
		TelemetrySec: cfg.TelemetrySec,
		OfflineQueue: cfg.OfflineQueue,
	})
}

// ApplyBusConfig 应用总线配置：先关掉旧实例，再按新配置重建。
//
// 运行时改配置需要重启总线（角色换了、密钥换了都得重新握手），
// 所以这里是"关闭 → 重建"。
func ApplyBusConfig(ctx context.Context, cfg conf.Bus) error {
	if err := bus.ValidateConfig(cfg); err != nil {
		return err
	}

	// fail-closed：开总线就必须配密钥，否则局域网内任何程序都能冒充从机接入
	role := bus.Role(cfg.Role)
	if role == "" {
		role = bus.RoleStandalone
	}

	old := global.GetBus()
	if old != nil {
		_ = old.Close()
		global.SetBus(nil)
	}

	if role == bus.RoleStandalone {
		busLog.Infof("总线未启用（role=standalone）")
		return nil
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
		QueueSize:    cfg.OfflineQueue,
	}

	switch role {
	case bus.RoleMaster:
		h := bus.NewHub(opt)
		if err := h.Start(ctx); err != nil {
			return fmt.Errorf("master 启动失败: %w", err)
		}
		global.SetBus(h)
		go consumeFromSlaves(ctx, h)

	case bus.RoleSlave:
		a := bus.NewAgent(opt)
		a.SetInventory(inventoryFunc())
		if err := a.Start(ctx); err != nil {
			return fmt.Errorf("slave 启动失败: %w", err)
		}
		global.SetBus(a)
		go handleDispatch(ctx, a)

		pump := newTelemetryPump(a, cfg.TelemetrySec, cfg.OfflineQueue)
		a.SetOnConnect(func() {
			pump.resetLast()
			pump.flush(ctx)
		})
		go pump.run(ctx)
	}

	busLog.Infof("总线已启动：role=%s node=%s", role, nodeID)
	return nil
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
			Meta:     p.Meta,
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
	cache := newDispatchCache(1024)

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

				// 幂等：同一步骤的重试只执行一次。
				// 从机执行完、结果在回程丢了，master 会重试；
				// 没有这层去重，写点位/合闸这类动作会被执行两次。
				res := cache.Do(dp.IdemKey, func() domain.ResultPayload {
					return runDispatch(exec, msg, dp)
				})

				_ = a.Send(ctx, msg.From, busMsg(domain.KindResult, res, msg.CorrID))
			}(m)
		}
	}
}

// runDispatch 执行一步并转换结果。
//
// 必须原样保留 lua/resp.lua 的契约，否则 resp.go / resp.abort
// 经过一次总线往返就会退化成普通失败。
func runDispatch(exec trcb.Execution, msg domain.Message, dp domain.DispatchPayload) domain.ResultPayload {
	start := time.Now()
	busLog.Infof("执行派发步骤 from=%s corr=%s idem=%s", msg.From, msg.CorrID, dp.IdemKey)

	ok, result, stage, err := exec.Exec("", dp.Script, dp.Params)
	busLog.Infof("派发步骤结束 corr=%s ok=%v err=%v 耗时=%s",
		msg.CorrID, ok, err, time.Since(start))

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
	return res
}

// dispatchCache 按幂等键缓存步骤执行结果。
//
// 三种情况都要覆盖：
//
//	重复请求在首次执行完之后到达 → 回缓存
//	重复请求在首次执行途中到达   → 等同一次执行的结果，而不是各跑一遍
//	键为空（老版本 master）      → 不退化为缓存，照常执行
type dispatchCache struct {
	mu       sync.Mutex
	max      int
	order    []string
	results  map[string]domain.ResultPayload
	inflight map[string]chan struct{}
}

func newDispatchCache(max int) *dispatchCache {
	if max <= 0 {
		max = 1024
	}
	return &dispatchCache{
		max:      max,
		results:  make(map[string]domain.ResultPayload),
		inflight: make(map[string]chan struct{}),
	}
}

// Do 同一个 key 只会真正执行一次。
func (c *dispatchCache) Do(key string, fn func() domain.ResultPayload) domain.ResultPayload {
	if key == "" {
		return fn()
	}

	c.mu.Lock()
	if r, ok := c.results[key]; ok {
		c.mu.Unlock()
		return r
	}
	if ch, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-ch // 等首次执行的结果，避免并发重跑
		c.mu.Lock()
		r := c.results[key]
		c.mu.Unlock()
		return r
	}
	ch := make(chan struct{})
	c.inflight[key] = ch
	c.mu.Unlock()

	r := fn()

	c.mu.Lock()
	c.results[key] = r
	c.order = append(c.order, key)
	for len(c.order) > c.max {
		delete(c.results, c.order[0])
		c.order = c.order[1:]
	}
	delete(c.inflight, key)
	close(ch)
	c.mu.Unlock()

	return r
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
			Meta: p.Meta,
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

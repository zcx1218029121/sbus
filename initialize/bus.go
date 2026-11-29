package initialize

import (
	"context"
	"encoding/json"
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
		go pushTelemetry(ctx, a, cfg.TelemetrySec)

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
				ok, result, stage, err := exec.Exec("", dp.Script, dp.Params)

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

// pushTelemetry slave 侧：把本地采集结果按周期上报 master。
//
// 只在内容变化时发，避免空转占带宽。
func pushTelemetry(ctx context.Context, a *bus.Agent, intervalSec int) {
	if intervalSec <= 0 {
		intervalSec = 1
	}
	t := time.NewTicker(time.Duration(intervalSec) * time.Second)
	defer t.Stop()

	last := make(map[string][]byte)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for _, m := range global.GVA_STORE.All() {
				tp := toTelemetry(m)
				raw, err := json.Marshal(tp)
				if err != nil {
					continue
				}
				if prev, ok := last[tp.ModelID]; ok && string(prev) == string(raw) {
					continue
				}
				if err := a.Send(ctx, "", busMsg(domain.KindTelemetry, tp, "")); err != nil {
					continue // 断线时不更新 last，恢复后会重发
				}
				last[tp.ModelID] = raw
			}
		}
	}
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

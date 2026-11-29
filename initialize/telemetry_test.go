package initialize

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"trcb/internal/domain"
)

// fakeSender 可编程的发送端：offline 时一律失败。
type fakeSender struct {
	offline bool
	sent    []domain.Message
}

func (f *fakeSender) Send(ctx context.Context, to domain.NodeID, m domain.Message) error {
	if f.offline {
		return errors.New("offline")
	}
	f.sent = append(f.sent, m)
	return nil
}

func telemetryMsg(modelID string) domain.Message {
	raw, _ := json.Marshal(domain.TelemetryPayload{ModelID: modelID})
	return domain.Message{Kind: domain.KindTelemetry, Payload: raw}
}

// TestPumpFlushesWhenOnline 在线时立刻发出，队列清空。
func TestPumpFlushesWhenOnline(t *testing.T) {
	s := &fakeSender{}
	p := newTelemetryPump(s, 1, 16)

	p.push(telemetryMsg("m1"))
	p.push(telemetryMsg("m2"))
	p.flush(context.Background())

	if len(s.sent) != 2 {
		t.Fatalf("已发送 %d 条, 期望 2", len(s.sent))
	}
	if queued, _, _ := p.stats(); queued != 0 {
		t.Fatalf("队列应清空, 实际 %d", queued)
	}
}

// TestPumpKeepsQueueWhenOffline 断线期间入队，不发、不丢。
func TestPumpKeepsQueueWhenOffline(t *testing.T) {
	s := &fakeSender{offline: true}
	p := newTelemetryPump(s, 1, 16)

	for i := 0; i < 5; i++ {
		p.push(telemetryMsg("m1"))
	}
	p.flush(context.Background())

	if len(s.sent) != 0 {
		t.Fatalf("断线时不应发出，实际 %d", len(s.sent))
	}
	if queued, _, _ := p.stats(); queued != 5 {
		t.Fatalf("队列应为 5, 实际 %d", queued)
	}
}

// TestPumpReplaysInOrderAfterReconnect 恢复后按原序补发。
func TestPumpReplaysInOrderAfterReconnect(t *testing.T) {
	s := &fakeSender{offline: true}
	p := newTelemetryPump(s, 1, 16)

	for _, id := range []string{"a", "b", "c"} {
		p.push(telemetryMsg(id))
	}
	p.flush(context.Background()) // 断线：全部留下

	s.offline = false
	p.flush(context.Background()) // 恢复：全部补发

	if len(s.sent) != 3 {
		t.Fatalf("应补发 3 条, 实际 %d", len(s.sent))
	}
	for i, want := range []string{"a", "b", "c"} {
		var tp domain.TelemetryPayload
		_ = json.Unmarshal(s.sent[i].Payload, &tp)
		if tp.ModelID != want {
			t.Fatalf("第 %d 条 = %s, 期望 %s（顺序必须保持）", i, tp.ModelID, want)
		}
	}
}

// TestPumpDropsOldestWhenFull 超限丢最旧的，保留最新。
func TestPumpDropsOldestWhenFull(t *testing.T) {
	s := &fakeSender{offline: true}
	p := newTelemetryPump(s, 1, 3)

	for _, id := range []string{"m1", "m2", "m3", "m4", "m5"} {
		p.push(telemetryMsg(id))
	}

	queued, _, dropped := p.stats()
	if queued != 3 {
		t.Fatalf("队列上限 3, 实际 %d", queued)
	}
	if dropped != 2 {
		t.Fatalf("应丢弃 2 条, 实际 %d", dropped)
	}

	// 重新连上后发出去的应该是最后三条
	s.offline = false
	p.flush(context.Background())
	if len(s.sent) != 3 {
		t.Fatalf("应发送 3 条, 实际 %d", len(s.sent))
	}
	for i, want := range []string{"m3", "m4", "m5"} {
		var tp domain.TelemetryPayload
		_ = json.Unmarshal(s.sent[i].Payload, &tp)
		if tp.ModelID != want {
			t.Fatalf("第 %d 条 = %s, 期望 %s", i, tp.ModelID, want)
		}
	}
}

// TestPumpStopsAtFirstFailure 冲刷中途失败要停下，剩余保留（不能跳过）。
func TestPumpStopsAtFirstFailure(t *testing.T) {
	s := &fakeSender{}
	p := newTelemetryPump(s, 1, 16)

	// 先正常发一条，然后断线
	p.push(telemetryMsg("a"))
	p.flush(context.Background())

	s.offline = true
	p.push(telemetryMsg("b"))
	p.push(telemetryMsg("c"))
	p.flush(context.Background())

	if queued, _, _ := p.stats(); queued != 2 {
		t.Fatalf("剩余队列应为 2, 实际 %d", queued)
	}
}

// TestPumpResetLastForcesResend 重连后必须重新上报全量快照。
//
// 场景：master 重启后状态存储是空的，而 slave 的 last 还记着"已发过"，
// 不重置的话看板会一直空白，直到下一次取值变化。
func TestPumpResetLastForcesResend(t *testing.T) {
	s := &fakeSender{}
	p := newTelemetryPump(s, 1, 16)

	// 模拟已经发过一轮
	p.mu.Lock()
	p.last["m1"] = []byte(`{"modelId":"m1"}`)
	p.mu.Unlock()

	p.resetLast()

	p.mu.Lock()
	n := len(p.last)
	p.mu.Unlock()
	if n != 0 {
		t.Fatalf("重置后 last 应为空, 实际 %d 项", n)
	}
}

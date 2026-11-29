package bus

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trcb/internal/domain"
)

// startPair 起一个 hub（挂在 httptest 上）和一个连过去的 agent。
func startPair(t *testing.T, hubSecret, agentSecret string) (*Hub, *Agent, context.CancelFunc) {
	t.Helper()

	h := NewHub(Options{Role: RoleMaster, NodeID: "M1", Secret: hubSecret, QueueSize: 16})
	mux := http.NewServeMux()
	mux.HandleFunc("/api/bus/ws", func(w http.ResponseWriter, r *http.Request) {
		if err := h.Upgrade(w, r); err != nil {
			t.Logf("upgrade: %v", err)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	addr := strings.TrimPrefix(srv.URL, "http://")
	a := NewAgent(Options{
		Role: RoleSlave, NodeID: "S1", MasterAddr: addr, Secret: agentSecret,
		HeartbeatSec: 1, QueueSize: 16,
	})

	ctx, cancel := context.WithCancel(context.Background())
	if err := a.Start(ctx); err != nil {
		t.Fatalf("agent 启动失败: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		_ = a.Close()
		_ = h.Close()
	})

	return h, a, cancel
}

func waitPeer(t *testing.T, h *Hub, id domain.NodeID) bool {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range h.Peers() {
			if p.ID == id {
				return true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// TestDispatchRoundTrip master 派发一步，slave 执行后回结果。
func TestDispatchRoundTrip(t *testing.T) {
	h, a, _ := startPair(t, "s3cret", "s3cret")

	if !waitPeer(t, h, "S1") {
		t.Fatal("slave 未出现在成员表中")
	}

	// slave 侧：收到 dispatch 就回 result
	go func() {
		for m := range a.Messages() {
			if m.Kind != domain.KindDispatch {
				continue
			}
			var dp domain.DispatchPayload
			_ = json.Unmarshal(m.Payload, &dp)
			raw, _ := json.Marshal(domain.ResultPayload{Status: 0, Msg: "done:" + dp.Script})
			_ = a.Send(context.Background(), m.From, domain.Message{
				Kind: domain.KindResult, CorrID: m.CorrID, Payload: raw, At: time.Now(),
			})
		}
	}()

	ctx := context.Background()
	rp, err := h.Call(ctx, "S1", domain.DispatchPayload{Script: "ping"}, 3*time.Second)
	if err != nil {
		t.Fatalf("Call 失败: %v", err)
	}
	if rp.Status != 0 {
		t.Fatalf("结果状态 = %d, 期望 0（%s）", rp.Status, rp.Msg)
	}
	if rp.Msg != "done:ping" {
		t.Fatalf("结果内容 = %q, 期望 done:ping", rp.Msg)
	}
}

// TestSecretRejected 密钥不对时不能加入成员表。
func TestSecretRejected(t *testing.T) {
	h, a, _ := startPair(t, "right-secret", "wrong-secret")

	// 给足握手时间，仍不应出现
	time.Sleep(600 * time.Millisecond)
	if waitPeerShort(h, "S1", 200*time.Millisecond) {
		t.Fatal("错误密钥不应加入成员表")
	}

	// agent 侧也不应该认为自己连上了
	if err := a.Send(context.Background(), "", domain.Message{Kind: domain.KindEvent}); err == nil {
		t.Fatal("错误密钥下 Send 应返回未连接")
	}
}

// waitPeerShort 在窗口期内是否出现指定成员。
func waitPeerShort(h *Hub, id domain.NodeID, window time.Duration) bool {
	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) {
		for _, p := range h.Peers() {
			if p.ID == id {
				return true
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// TestDispatchToUnknownNode 目标不在线时立即失败，不等待超时。
func TestDispatchToUnknownNode(t *testing.T) {
	h, _, _ := startPair(t, "s3cret", "s3cret")
	if !waitPeer(t, h, "S1") {
		t.Fatal("slave 未上线")
	}

	start := time.Now()
	_, err := h.Call(context.Background(), "NOPE", domain.DispatchPayload{Script: "x"}, 5*time.Second)
	if err == nil {
		t.Fatal("发往不存在的节点应报错")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("应立即失败，实际耗时 %v", elapsed)
	}
}

package bus

import (
	"context"
	"encoding/json"
	"errors"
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

// ---- 步骤路由 ----

// fakeLocal 记录本地执行次数。
type fakeLocal struct {
	calls int
	des   string
}

func (f *fakeLocal) Exec(des, payload string, params map[string]string) (bool, string, int, error) {
	f.calls++
	f.des = des
	return true, "local:" + payload, -1, nil
}

// echoSlave 让 agent 对 dispatch 回一个固定结果。
func echoSlave(a *Agent, reply domain.ResultPayload) {
	go func() {
		for m := range a.Messages() {
			if m.Kind != domain.KindDispatch {
				continue
			}
			raw, _ := json.Marshal(reply)
			_ = a.Send(context.Background(), m.From, domain.Message{
				Kind: domain.KindResult, CorrID: m.CorrID, Payload: raw, At: time.Now(),
			})
		}
	}()
}

// TestRouterLocal 空 Des 与 local 都走本地。
func TestRouterLocal(t *testing.T) {
	local := &fakeLocal{}
	r := NewRouter(local, nil, time.Second)

	for _, des := range []string{"", "local", "LOCAL"} {
		ok, result, stage, err := r.Exec(des, "s", nil)
		if err != nil || !ok {
			t.Fatalf("des=%q 本地执行失败: ok=%v err=%v", des, ok, err)
		}
		if stage != -1 {
			t.Fatalf("des=%q stage = %d, 期望 -1", des, stage)
		}
		if result != "local:s" {
			t.Fatalf("des=%q result = %q", des, result)
		}
	}
	if local.calls != 3 {
		t.Fatalf("本地执行次数 = %d, 期望 3", local.calls)
	}
}

// TestRouterRemote node: 前缀把步骤派发到远端节点。
func TestRouterRemote(t *testing.T) {
	h, a, _ := startPair(t, "s3cret", "s3cret")
	if !waitPeer(t, h, "S1") {
		t.Fatal("slave 未上线")
	}
	echoSlave(a, domain.ResultPayload{Status: 0, Payload: json.RawMessage(`{"who":"S1"}`)})

	local := &fakeLocal{}
	r := NewRouter(local, h, 3*time.Second)

	ok, result, _, err := r.Exec("node:S1", "s", nil)
	if err != nil {
		t.Fatalf("远端执行失败: %v", err)
	}
	if !ok {
		t.Fatal("远端执行应成功")
	}
	if result != `{"who":"S1"}` {
		t.Fatalf("result = %q", result)
	}
	if local.calls != 0 {
		t.Fatalf("不应落到本地执行，实际 %d 次", local.calls)
	}
}

// TestRouterByModel 按能力清单找到持有该模型的节点。
func TestRouterByModel(t *testing.T) {
	h, a, _ := startPair(t, "s3cret", "s3cret")
	a.SetInventory(func() []domain.InventoryItem {
		return []domain.InventoryItem{{ModelID: "smoke", Name: "冒烟", Enabled: true}}
	})
	// 重连后才会重新上报清单
	if !waitPeer(t, h, "S1") {
		t.Fatal("slave 未上线")
	}
	waitInventory(t, h, "S1")

	echoSlave(a, domain.ResultPayload{Status: 0, Payload: json.RawMessage(`"ok"`)})

	r := NewRouter(&fakeLocal{}, h, 3*time.Second)
	ok, _, _, err := r.Exec("model:smoke", "s", nil)
	if err != nil || !ok {
		t.Fatalf("按模型路由失败: ok=%v err=%v", ok, err)
	}

	// 不存在的模型按可重试失败返回（节点可能只是暂时离线）
	ok, reason, _, err := r.Exec("model:nope", "s", nil)
	if err != nil {
		t.Fatalf("不应返回 Abort 错误: %v", err)
	}
	if ok || reason == "" {
		t.Fatalf("未知模型应失败并给出原因, ok=%v reason=%q", ok, reason)
	}
}

// TestRouterUnknown 未知目标立即失败，不静默本地执行。
//
// 这里要区分两类：
//
//	临时不可达（node: 指定的从机还没连上来）→ 可重试，不判死
//	配置写错（裸字符串、node: 后为空）  → 永久错误，立刻暴露
func TestRouterUnknown(t *testing.T) {
	h, _, _ := startPair(t, "s3cret", "s3cret")
	if !waitPeer(t, h, "S1") {
		t.Fatal("slave 未上线")
	}

	local := &fakeLocal{}
	r := NewRouter(local, h, time.Second)

	// 临时不可达：从机重启、还没连上来，按可重试的失败返回
	for _, des := range []string{"node:NOPE", "model:nope"} {
		ok, reason, _, err := r.Exec(des, "s", nil)
		if err != nil {
			t.Fatalf("des=%q 属临时不可达，不应 Abort: %v", des, err)
		}
		if ok || reason == "" {
			t.Fatalf("des=%q 应失败并给出原因, ok=%v", des, ok)
		}
	}

	// 配置写错：重试多久都不会好，必须返回错误让引擎立刻判死
	for _, des := range []string{"随便一个字符串", "node:"} {
		_, _, _, err := r.Exec(des, "s", nil)
		if err == nil {
			t.Fatalf("des=%q 属配置错误，应返回 Abort 错误", des)
		}
		if !errors.Is(err, ErrPermanentTarget) {
			t.Fatalf("des=%q 应标记为永久错误: %v", des, err)
		}
	}

	if local.calls != 0 {
		t.Fatal("未知目标不应落到本地执行")
	}

	// 空目标按约定就是本地执行
	ok, _, _, err := r.Exec("", "s", nil)
	if err != nil || !ok {
		t.Fatalf("空目标应在本地执行: ok=%v err=%v", ok, err)
	}
}

func waitInventory(t *testing.T, h *Hub, id domain.NodeID) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range h.Peers() {
			if p.ID == id && len(p.Inventory) > 0 {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("能力清单未上报")
}

// TestEmptySecretRejectsPeer master 未配置密钥时，谁都不许接入。
//
// 空密钥等于"局域网内任何人都能冒充从机并下发 dispatch 执行 Lua"，
// 所以必须 fail-closed，而不是"空即放行"。
func TestEmptySecretRejectsPeer(t *testing.T) {
	h, _, _ := startPair(t, "", "whatever")

	time.Sleep(500 * time.Millisecond)
	if waitPeerShort(h, "S1", 200*time.Millisecond) {
		t.Fatal("master 未配置密钥时不应接受任何节点")
	}
}

// TestAgentRequiresSecret slave 没配密钥不允许启动。
func TestAgentRequiresSecret(t *testing.T) {
	a := NewAgent(Options{Role: RoleSlave, NodeID: "S1", MasterAddr: "127.0.0.1:1"})
	if err := a.Start(context.Background()); err == nil {
		t.Fatal("空密钥应拒绝启动")
	}
}

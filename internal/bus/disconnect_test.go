package bus

import (
	"testing"
	"time"
)

// TestHubCloseDisconnectsAgent master 关闭后，slave 应尽快感知断开。
func TestHubCloseDisconnectsAgent(t *testing.T) {
	h, a, _ := startPair(t, "s3cret", "s3cret")
	if !waitPeer(t, h, "S1") {
		t.Fatal("slave 未上线")
	}
	if !a.Connected() {
		t.Fatal("agent 应处于连接状态")
	}

	start := time.Now()
	_ = h.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !a.Connected() {
			t.Logf("断开感知耗时 %v", time.Since(start))
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("hub 关闭 3 秒后 agent 仍认为连接存在（耗时上限已过）")
}

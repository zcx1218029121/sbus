package branch

import (
	"testing"
	"time"
)

// TestNoticeWithoutCallbackFailsFast 未配置回调地址时必须立刻失败。
//
// 原实现会带着 SetRetryCount(1024) 且没有超时去请求空地址，
// 每个任务结束都空转上千次，把编排引擎的主循环一起卡住。
func TestNoticeWithoutCallbackFailsFast(t *testing.T) {
	c := NewHttpBranchChannel("")

	start := time.Now()
	err := c.Notice([]byte(`{"seq":"x"}`))
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("空回调地址应返回错误")
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("应立即失败，实际耗时 %v", elapsed)
	}
}

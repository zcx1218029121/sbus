package branch

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"trcb/model"

	"github.com/gin-gonic/gin"
)

// fakeChannel 记录投递，可阻塞。
type fakeChannel struct {
	mu        sync.Mutex
	notices   [][]byte
	publishes [][]byte
	block     chan struct{} // 非 nil 时 Notice 阻塞到关闭
}

func (f *fakeChannel) Exec(*model.MainBranch)             {}
func (f *fakeChannel) ReciveChan() chan *model.MainBranch { return nil }
func (f *fakeChannel) Mount(*gin.Context)                 {}

func (f *fakeChannel) Notice(payload []byte) error {
	if f.block != nil {
		<-f.block
	}
	f.mu.Lock()
	f.notices = append(f.notices, append([]byte(nil), payload...))
	f.mu.Unlock()
	return nil
}

func (f *fakeChannel) Publish(res any) error {
	raw, _ := res.([]byte)
	f.mu.Lock()
	f.publishes = append(f.publishes, append([]byte(nil), raw...))
	f.mu.Unlock()
	return nil
}

func (f *fakeChannel) snapshot() (notices, publishes [][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.notices...), append([][]byte(nil), f.publishes...)
}

// TestAsyncDoesNotBlockCaller 北向卡住时，调用方必须立刻返回。
//
// 原实现里 Notice 是同步的：回调服务不可达会把编排引擎的主循环一起拖住。
func TestAsyncDoesNotBlockCaller(t *testing.T) {
	block := make(chan struct{})
	f := &fakeChannel{block: block}
	c := NewAsyncChannel(f, 16)
	defer close(block)

	start := time.Now()
	for i := 0; i < 8; i++ {
		if err := c.Notice([]byte(`{"seq":"x"}`)); err != nil {
			t.Fatalf("Notice 返回错误: %v", err)
		}
		if err := c.Publish([]byte(`{"v":1}`)); err != nil {
			t.Fatalf("Publish 返回错误: %v", err)
		}
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("入队不应阻塞，实际耗时 %v", elapsed)
	}
}

// TestAsyncPreservesOrder 单协程投递，顺序必须保持。
func TestAsyncPreservesOrder(t *testing.T) {
	f := &fakeChannel{}
	c := NewAsyncChannel(f, 16)

	for _, s := range []string{"a", "b", "c"} {
		c.Notice([]byte(s))
	}
	c.Publish([]byte(`{"p":1}`))

	waitFor(t, func() bool {
		n, p := f.snapshot()
		return len(n) == 3 && len(p) == 1
	})

	notices, _ := f.snapshot()
	for i, want := range []string{"a", "b", "c"} {
		if string(notices[i]) != want {
			t.Fatalf("第 %d 条 = %q, 期望 %q", i, notices[i], want)
		}
	}
}

// TestAsyncDropsOldestWhenFull 队列满时丢最旧的，并计数。
func TestAsyncDropsOldestWhenFull(t *testing.T) {
	block := make(chan struct{})
	f := &fakeChannel{block: block}
	c := NewAsyncChannel(f, 2)
	defer close(block)

	// 第 1 条会被协程取走并卡住，之后队列只能容纳 2 条
	for i := 0; i < 10; i++ {
		c.Notice([]byte("x"))
	}

	queued, _, _, dropped := c.Stats()
	if dropped == 0 {
		t.Fatalf("应有丢弃，实际 0（queued=%d）", queued)
	}
	if queued > 2 {
		t.Fatalf("队列不应超过容量 2, 实际 %d", queued)
	}
}

// TestHttpPublishDoesNotDoubleEncode 已经是 JSON 的 []byte 不能再被 marshal。
//
// 原实现把 []byte 二次编码成 base64 字符串，平台侧收到的不是对象。
func TestHttpPublishDoesNotDoubleEncode(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	ch := NewHttpBranchChannel(srv.URL)
	if err := ch.Publish([]byte(`{"hello":"world"}`)); err != nil {
		t.Fatalf("Publish 失败: %v", err)
	}

	if string(body) != `{"hello":"world"}` {
		t.Fatalf("请求体 = %s, 期望原始 JSON（不应被 base64 或二次编码）", body)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("等待超时")
}

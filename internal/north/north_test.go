package north

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"trcb/model"
)

// fakeLink 可编程传输：offline 时发送失败。
type fakeLink struct {
	mu     sync.Mutex
	online bool
	sent   []sentMsg
	state  State
}

type sentMsg struct {
	topic   string
	payload []byte
}

func (f *fakeLink) Name() string { return "fake" }
func (f *fakeLink) State() State {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}
func (f *fakeLink) Start(context.Context) error {
	f.mu.Lock()
	f.online = true
	f.state = StateOnline
	f.mu.Unlock()
	return nil
}
func (f *fakeLink) Send(ctx context.Context, topic string, payload []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.online {
		return errors.New("offline")
	}
	f.sent = append(f.sent, sentMsg{topic: topic, payload: append([]byte(nil), payload...)})
	return nil
}
func (f *fakeLink) Close(context.Context) error { return nil }

func (f *fakeLink) setOnline(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.online = v
	if v {
		f.state = StateOnline
	} else {
		f.state = StateBackoff
	}
}

func (f *fakeLink) messages() []sentMsg {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentMsg(nil), f.sent...)
}

func newTestGateway(t *testing.T, link Link, size int) *Gateway {
	t.Helper()
	g := NewGateway(link, size)
	g.SetBackoff(time.Millisecond, 2*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	t.Cleanup(func() { _ = g.Close() })
	return g
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待超时")
}

// TestGatewayQueuesWhileOffline 断线时消息留在队列，恢复后按序补发。
func TestGatewayQueuesWhileOffline(t *testing.T) {
	link := &fakeLink{}
	g := newTestGateway(t, link, 16)

	link.setOnline(false)
	for _, s := range []string{"a", "b", "c"} {
		if err := g.Send(context.Background(), "t", []byte(s), ""); err != nil {
			t.Fatalf("Send 失败: %v", err)
		}
	}

	time.Sleep(30 * time.Millisecond)
	if n := len(link.messages()); n != 0 {
		t.Fatalf("断线时不应发出，实际 %d", n)
	}

	link.setOnline(true)
	waitFor(t, func() bool { return len(link.messages()) == 3 })

	for i, want := range []string{"a", "b", "c"} {
		if got := string(link.messages()[i].payload); got != want {
			t.Fatalf("第 %d 条 = %q, 期望 %q（顺序必须保持）", i, got, want)
		}
	}
}

// TestGatewayDropsOldestWhenFull 队列满时丢最旧的。
func TestGatewayDropsOldestWhenFull(t *testing.T) {
	link := &fakeLink{}
	g := newTestGateway(t, link, 2)

	link.setOnline(false)
	for i := 0; i < 10; i++ {
		g.Send(context.Background(), "t", []byte("x"), "")
	}

	if st := g.Stats(); st.Dropped == 0 {
		t.Fatalf("应有丢弃，实际 0（队列 %d）", st.Queued)
	}
	// 容量 2 之外最多再加一条正在重试的（front），不会无限增长
	if st := g.Stats(); st.Queued > 3 {
		t.Fatalf("队列不应超过 容量+1, 实际 %d", st.Queued)
	}
}

// TestGatewayDedupesByKey 相同 key 只投递一次。
func TestGatewayDedupesByKey(t *testing.T) {
	link := &fakeLink{}
	g := newTestGateway(t, link, 16)

	for i := 0; i < 3; i++ {
		if err := g.Send(context.Background(), "t", []byte("x"), "same-key"); err != nil {
			t.Fatalf("Send 失败: %v", err)
		}
	}

	waitFor(t, func() bool { return len(link.messages()) >= 1 })
	time.Sleep(30 * time.Millisecond)

	if n := len(link.messages()); n != 1 {
		t.Fatalf("同一 key 应只投递一次，实际 %d", n)
	}
	if st := g.Stats(); st.Deduped != 2 {
		t.Fatalf("去重计数 = %d, 期望 2", st.Deduped)
	}
}

// TestHTTPLinkSendsRawPayload HTTP 传输不能把 payload 二次编码。
func TestHTTPLinkSendsRawPayload(t *testing.T) {
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	link := NewHTTPLink(srv.URL)
	if err := link.Start(context.Background()); err != nil {
		t.Fatalf("启动失败: %v", err)
	}

	if err := link.Send(context.Background(), "", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	if string(body) != `{"a":1}` {
		t.Fatalf("请求体 = %s, 期望原始 JSON", body)
	}
}

// TestHTTPLinkReportsBadStatus 回调返回 5xx 要能识别为失败。
func TestHTTPLinkReportsBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()

	link := NewHTTPLink(srv.URL)
	_ = link.Start(context.Background())

	if err := link.Send(context.Background(), "", []byte(`{}`)); err == nil {
		t.Fatal("HTTP 500 应返回错误")
	}
	if link.State() != StateBackoff {
		t.Fatalf("状态 = %s, 期望 backoff", link.State())
	}
}

// TestChannelRoutesTopics 上报走 reportTopic，通知走 sendTopic。
func TestChannelRoutesTopics(t *testing.T) {
	link := &fakeLink{}
	g := newTestGateway(t, link, 16)

	ch := NewChannel("send-topic", "report-topic", nil, nil)
	ch.SetGateway(g)

	if err := ch.Publish([]byte(`{"v":1}`)); err != nil {
		t.Fatalf("Publish 失败: %v", err)
	}
	if err := ch.Notice([]byte(`{"seq":"s"}`)); err != nil {
		t.Fatalf("Notice 失败: %v", err)
	}

	waitFor(t, func() bool { return len(link.messages()) == 2 })

	msgs := link.messages()
	if msgs[0].topic != "report-topic" {
		t.Fatalf("第 1 条 topic = %q, 期望 report-topic", msgs[0].topic)
	}
	if msgs[1].topic != "send-topic" {
		t.Fatalf("第 2 条 topic = %q, 期望 send-topic", msgs[1].topic)
	}
}

// TestChannelExecDispatches 标准任务应进入接收通道。
//
// 平台报文 -> 标准任务的转换在 internal/app/ingress，这里只测
// "转换完成之后能不能落到引擎的接收通道"。
func TestChannelExecDispatches(t *testing.T) {
	ch := NewChannel("s", "r", nil, nil)

	ch.Exec(&model.MainBranch{Seq: "down-1", MaxRetry: 1})

	select {
	case mb := <-ch.ReciveChan():
		if mb.Seq != "down-1" {
			t.Fatalf("Seq = %q", mb.Seq)
		}
		if mb.MaxRetry != 1 {
			t.Fatalf("MaxRetry = %d", mb.MaxRetry)
		}
	case <-time.After(time.Second):
		t.Fatal("下发消息未进入接收通道")
	}
}

var _ = model.MainBranch{}

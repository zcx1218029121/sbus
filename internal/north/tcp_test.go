package north

import (
	"bufio"
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

// tcpStub 一个裸 TCP 对端：收行、发线。
type tcpStub struct {
	ln   net.Listener
	addr string

	mu     sync.Mutex
	conn   net.Conn
	lines  chan string
	connCh chan struct{}
}

func startTCPStub(t *testing.T) *tcpStub {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	s := &tcpStub{
		ln:     ln,
		addr:   ln.Addr().String(),
		lines:  make(chan string, 8),
		connCh: make(chan struct{}, 1),
	}
	go s.accept()
	t.Cleanup(func() {
		_ = ln.Close()
		s.mu.Lock()
		if s.conn != nil {
			_ = s.conn.Close()
		}
		s.mu.Unlock()
	})
	return s
}

func (s *tcpStub) accept() {
	c, err := s.ln.Accept()
	if err != nil {
		return
	}
	s.mu.Lock()
	s.conn = c
	s.mu.Unlock()
	select {
	case s.connCh <- struct{}{}:
	default:
	}

	sc := bufio.NewScanner(c)
	for sc.Scan() {
		s.lines <- sc.Text()
	}
}

// push 给客户端发一行。
func (s *tcpStub) push(t *testing.T, line string) {
	t.Helper()
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	if c == nil {
		t.Fatal("没有已连接的对端")
	}
	if _, err := c.Write([]byte(line + "\n")); err != nil {
		t.Fatalf("推送失败: %v", err)
	}
}

func waitOnline(t *testing.T, l *TCPLink) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if l.State() == StateOnline {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("link 未上线，状态 %s", l.State())
}

// TestTCPLinkSendFrames 发送要按行分帧（末尾补 \n）。
func TestTCPLinkSendFrames(t *testing.T) {
	stub := startTCPStub(t)

	link, err := NewTCPLink(stub.addr, "tcp-chan", "", nil)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := link.Start(ctx); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	defer func() { _ = link.Close(ctx) }()

	waitOnline(t, link)

	if err := link.Send(ctx, "", []byte(`{"gid":"G1"}`)); err != nil {
		t.Fatalf("发送失败: %v", err)
	}

	select {
	case line := <-stub.lines:
		if line != `{"gid":"G1"}` {
			t.Fatalf("对端收到 %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("对端没收到报文")
	}
}

// TestTCPLinkReceivesLine 对端发一行，回调收到原文（不含换行）。
func TestTCPLinkReceivesLine(t *testing.T) {
	stub := startTCPStub(t)

	type got struct {
		topic   string
		payload string
	}
	ch := make(chan got, 4)

	link, err := NewTCPLink(stub.addr, "tcp-chan", "", func(topic string, payload []byte) {
		select {
		case ch <- got{topic, string(payload)}:
		default:
		}
	})
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := link.Start(ctx); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	defer func() { _ = link.Close(ctx) }()

	waitOnline(t, link)
	stub.push(t, `{"orderNo":"ORD-1"}`)

	select {
	case g := <-ch:
		if g.topic != "tcp-chan" {
			t.Fatalf("逻辑通道 = %q，期望 tcp-chan", g.topic)
		}
		if g.payload != `{"orderNo":"ORD-1"}` {
			t.Fatalf("payload = %q", g.payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("没收到对端报文")
	}
}

// TestTCPLinkSendWithoutConn 没连上时发送要报错，由 Gateway 决定是否重试。
func TestTCPLinkSendWithoutConn(t *testing.T) {
	link, err := NewTCPLink("127.0.0.1:1", "x", "", nil)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if err := link.Send(context.Background(), "", []byte("{}")); err == nil {
		t.Fatal("未连接时应报错")
	}
}

// TestTCPLinkRequiresAddr 没配地址时启动即失败，不要静默空转。
func TestTCPLinkRequiresAddr(t *testing.T) {
	link, err := NewTCPLink("", "x", "", nil)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	if err := link.Start(context.Background()); err == nil {
		t.Fatal("未配置地址应报错")
	}
}

// TestTCPLinkReconnects 对端断开后应自动重连。
func TestTCPLinkReconnects(t *testing.T) {
	stub := startTCPStub(t)

	link, err := NewTCPLink(stub.addr, "tcp-chan", "", nil)
	if err != nil {
		t.Fatalf("创建失败: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := link.Start(ctx); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	defer func() { _ = link.Close(ctx) }()

	waitOnline(t, link)

	// 掐断连接
	stub.mu.Lock()
	_ = stub.conn.Close()
	stub.mu.Unlock()

	// 对端重新接受连接后应回到 online
	go func() {
		c, err := stub.ln.Accept()
		if err != nil {
			return
		}
		stub.mu.Lock()
		stub.conn = c
		stub.mu.Unlock()
	}()

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if link.State() == StateOnline {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("未重连，状态 %s", link.State())
}

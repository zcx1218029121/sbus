package north

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"

	"time"
	"trcb/internal/seam"
	"trcb/logger"
)

var tcpLog = logger.WithField("TCP🔌", "裸tcp")

// TCPLink 裸 TCP 连接层：连到平台的 TCP 端口，收发字节。
//
// 为什么需要它：有些平台不提供 MQTT/HTTP，只给一个裸 socket。
// 这类接入不需要新写一套上报逻辑 —— 报文照样交给接缝（Lua）处理，
// 这里只负责"把字节送出去、把字节收回来"。
//
// 分帧与解析交给 Codec：链路不认识任何协议。
// 默认的 line（行分隔 JSON）适合大多数平台；二进制协议注册一个
// LenPrefixCodec 或自己的 Codec 即可，连接层不用改。
type TCPLink struct {
	addr      string
	channel   string
	onInbound func(topic string, payload []byte)

	// codec 解析协议：帧 -> 报文（帧类型 + 内容）
	// framer 拆包/封包：字节流 -> 帧
	// 链路两者都不认识，换协议只需换 codec。
	codec  seam.Codec
	framer seam.Framer

	// OnConnect / OnDisconnect 连接生命周期回调，用于维护会话。
	OnConnect    func(remote string)
	OnDisconnect func()

	// dialTimeout 建连超时
	dialTimeout time.Duration

	mu    sync.RWMutex
	state State
	conn  net.Conn

	writeMu sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewTCPLink 创建裸 TCP 传输。
//
// channel 是"逻辑主题"：TCP 没有主题概念，入站规则用这个名字匹配，
// 一般配成平台上标识本机的通道名或直接沿用 ReceiveTopic。
func NewTCPLink(addr, channel, codecName string, onInbound func(topic string, payload []byte)) (*TCPLink, error) {
	codec, err := seam.CodecByName(codecName)
	if err != nil {
		return nil, err
	}
	return &TCPLink{
		addr:        addr,
		channel:     channel,
		onInbound:   onInbound,
		codec:       codec,
		framer:      seam.FramerOf(codec),
		dialTimeout: 5 * time.Second,
		state:       StateConnecting,
		done:        make(chan struct{}),
	}, nil
}

func (l *TCPLink) Name() string { return "tcp" }

func (l *TCPLink) State() State {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.state
}

func (l *TCPLink) setState(s State) {
	l.mu.Lock()
	l.state = s
	l.mu.Unlock()
}

// Start 后台建连并持续读，断线后指数退避重连，直到 ctx 取消。
func (l *TCPLink) Start(ctx context.Context) error {
	if l.addr == "" {
		return errors.New("tcp: 未配置对端地址")
	}
	ctx, cancel := context.WithCancel(ctx)
	l.cancel = cancel
	go l.run(ctx)
	return nil
}

func (l *TCPLink) run(ctx context.Context) {
	defer close(l.done)

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			l.setState(StateClosed)
			return
		}

		conn, err := (&net.Dialer{Timeout: l.dialTimeout}).DialContext(ctx, "tcp", l.addr)
		if err != nil {
			l.setState(StateBackoff)
			if !sleepCtx(ctx, backoff) {
				l.setState(StateClosed)
				return
			}
			backoff = nextBackoff(backoff)
			continue
		}

		backoff = time.Second
		l.mu.Lock()
		l.conn = conn
		l.mu.Unlock()
		l.setState(StateOnline)
		if l.OnConnect != nil {
			l.OnConnect(conn.RemoteAddr().String())
		}

		l.readLoop(ctx, conn)

		l.mu.Lock()
		l.conn = nil
		l.mu.Unlock()
		_ = conn.Close()
		if l.OnDisconnect != nil {
			l.OnDisconnect()
		}

		if ctx.Err() != nil {
			l.setState(StateClosed)
			return
		}
		l.setState(StateBackoff)
		if !sleepCtx(ctx, backoff) {
			l.setState(StateClosed)
			return
		}
		backoff = nextBackoff(backoff)
	}
}

// topic 把"逻辑通道 + 帧类型"拼成入站规则匹配用的主题。
//
// 一个 TCP 连接上可能跑多种帧（遥测/遥信/命令），
// 拼成 通道/kind 之后，规则既可以写 通道/+ 全接，也可以只接某一种。
func (l *TCPLink) topic(kind string) string {
	if kind == "" {
		return l.channel
	}
	if l.channel == "" {
		return kind
	}
	return l.channel + "/" + kind
}

// readLoop 用解析协议把字节流切成报文，交给回调。
func (l *TCPLink) readLoop(ctx context.Context, conn net.Conn) {
	r := bufio.NewReaderSize(conn, 64*1024)
	for {
		if ctx.Err() != nil {
			return
		}
		frame, err := l.framer.ReadFrame(r)
		if err != nil {
			if err != io.EOF {
				// 解析失败就断链重连：继续读只会错位
				tcpLog.Errorf("tcp 拆包失败 codec=%s: %v", l.codec.Name(), err)
			}
			return
		}
		kind, payload, perr := l.codec.Parse(frame)
		if perr != nil {
			tcpLog.Errorf("tcp 解包失败 codec=%s: %v", l.codec.Name(), perr)
			continue // 单帧解析失败不必然断链，但语义对不上就丢这一帧
		}
		if len(payload) == 0 {
			continue
		}
		if l.onInbound != nil {
			l.onInbound(l.topic(kind), payload)
		}
	}
}

// Send 发送一条报文，自动补换行作为分帧。
func (l *TCPLink) Send(ctx context.Context, topic string, payload []byte) error {
	l.mu.RLock()
	conn := l.conn
	l.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("tcp: 连接未就绪（%s）", l.addr)
	}

	// 出站把 topic 当帧类型交给 codec：私有协议可以据此决定帧头
	frame, err := l.codec.Build(topic, payload)
	if err != nil {
		return fmt.Errorf("tcp: 封包失败: %w", err)
	}
	frame, err = l.framer.WriteFrame(frame)
	if err != nil {
		return fmt.Errorf("tcp: 编码失败: %w", err)
	}

	l.writeMu.Lock()
	defer l.writeMu.Unlock()

	// 写超时，避免对端不读导致永久阻塞
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(frame); err != nil {
		return fmt.Errorf("tcp: 发送失败: %w", err)
	}
	return nil
}

// Close 关闭连接并停止重连。
func (l *TCPLink) Close(_ context.Context) error {
	if l.cancel != nil {
		l.cancel()
	}

	l.mu.Lock()
	conn := l.conn
	l.conn = nil
	l.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	l.setState(StateClosed)
	return nil
}

func nextBackoff(cur time.Duration) time.Duration {
	next := cur * 2
	if next > 30*time.Second {
		next = 30 * time.Second
	}
	return next
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

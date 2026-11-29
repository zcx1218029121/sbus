package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"trcb/internal/domain"
	"trcb/logger"

	"github.com/gorilla/websocket"
)

var agentLog = logger.WithField("Bus🚌", "agent")

// ErrNotConnected 当前未连上 master。
var ErrNotConnected = errors.New("bus: 未连接 master")

// Agent 是 slave 侧：主动出站连 master，接收派发、上报数据。
//
// 刻意不监听任何端口 —— 现场不存在"master 能连上 slave"的前提，
// 只有"slave 能连上 master"。
type Agent struct {
	opt Options
	in  chan domain.Message

	mu   sync.RWMutex
	conn *peerConn

	inventory func() []domain.InventoryItem
	// onConnect 握手成功后回调，用于立刻冲刷离线队列
	onConnect func()

	closeOnce sync.Once
	closed    chan struct{}
}

// NewAgent 创建 slave。
func NewAgent(opt Options) *Agent {
	if opt.Role == "" {
		opt.Role = RoleSlave
	}
	return &Agent{
		opt:    opt,
		in:     make(chan domain.Message, opt.queueSize()),
		closed: make(chan struct{}),
	}
}

// SetInventory 设置能力清单提供者。连接建立后自动上报。
func (a *Agent) SetInventory(f func() []domain.InventoryItem) { a.inventory = f }

// SetOnConnect 设置握手成功后的回调。
func (a *Agent) SetOnConnect(f func()) { a.onConnect = f }

// Start 启动后台连接与重连。
func (a *Agent) Start(ctx context.Context) error {
	if a.opt.MasterAddr == "" {
		return errors.New("bus: slave 缺少 MasterAddr")
	}
	if a.opt.Secret == "" {
		return errors.New("bus: slave 缺少总线密钥（Bus.Secret）")
	}
	go a.run(ctx)
	return nil
}

func (a *Agent) run(ctx context.Context) {
	min, max := a.opt.reconnectRange()
	backoff := min

	for {
		select {
		case <-ctx.Done():
			return
		case <-a.closed:
			return
		default:
		}

		connected, err := a.session(ctx)
		if err != nil && !errors.Is(err, ErrNotConnected) {
			agentLog.Warnf("与 master 的会话结束: %v", err)
		}
		a.clearConn()

		if connected {
			backoff = min // 连上过就重置退避
		}

		select {
		case <-ctx.Done():
			return
		case <-a.closed:
			return
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > max {
			backoff = max
		}
	}
}

// session 建立一次连接并跑到断开为止。connected 表示是否握手成功过。
func (a *Agent) session(ctx context.Context) (connected bool, err error) {
	target := url.URL{Scheme: "ws", Host: a.opt.MasterAddr, Path: "/api/bus/ws"}
	ws, _, err := websocket.DefaultDialer.Dial(target.String(), nil)
	if err != nil {
		agentLog.Warnf("连接 master %s 失败: %v", a.opt.MasterAddr, err)
		return false, err
	}

	c := newPeerConn(ws, a.opt.queueSize())
	defer c.close()

	// hello
	if !c.write(reply(a.opt.NodeID, "", domain.KindHello, domain.HelloPayload{
		NodeID: a.opt.NodeID,
		Role:   string(a.opt.Role),
		Name:   a.opt.Name,
		Secret: a.opt.Secret,
	}, "")) {
		return false, ErrNotConnected
	}

	ack, err := c.read()
	if err != nil {
		return false, fmt.Errorf("等待 hello 应答失败: %w", err)
	}
	var hp domain.HelloAckPayload
	if err := json.Unmarshal(ack.Payload, &hp); err != nil {
		return false, fmt.Errorf("hello 应答解析失败: %w", err)
	}
	if !hp.OK {
		return false, fmt.Errorf("master 拒绝加入: %s", hp.Msg)
	}

	a.setConn(c)
	agentLog.Infof("已连接 master %s（节点 %s）", a.opt.MasterAddr, a.opt.NodeID)

	// 能力清单
	a.sendInventory(c)

	// 连上就冲刷离线队列
	if a.onConnect != nil {
		go a.onConnect()
	}

	// 心跳
	hbCtx, hbCancel := context.WithCancel(ctx)
	defer hbCancel()
	go a.heartbeat(hbCtx, c)

	// 读循环
	for {
		m, err := c.read()
		if err != nil {
			return true, nil // 会话正常结束（连接断开）
		}
		select {
		case a.in <- m:
		case <-a.closed:
			return true, nil
		case <-ctx.Done():
			return true, nil
		}
	}
}

func (a *Agent) heartbeat(ctx context.Context, c *peerConn) {
	t := time.NewTicker(a.opt.heartbeat())
	defer t.Stop()
	start := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			return
		case <-t.C:
			if !c.write(reply(a.opt.NodeID, "", domain.KindHeartbeat, domain.HeartbeatPayload{
				UptimeSec: int(time.Since(start).Seconds()),
				QueueLen:  len(c.send),
			}, "")) {
				return
			}
		}
	}
}

func (a *Agent) sendInventory(c *peerConn) {
	if a.inventory == nil {
		return
	}
	items := a.inventory()
	c.write(reply(a.opt.NodeID, "", domain.KindInventory, domain.InventoryPayload{Items: items}, ""))
}

// Send 发往 master。
func (a *Agent) Send(ctx context.Context, to domain.NodeID, m domain.Message) error {
	a.mu.RLock()
	c := a.conn
	a.mu.RUnlock()

	if c == nil {
		return ErrNotConnected
	}
	if m.From == "" {
		m.From = a.opt.NodeID
	}
	if m.To == "" {
		m.To = to
	}
	if m.At.IsZero() {
		m.At = time.Now()
	}
	if !c.write(m) {
		return ErrNotConnected
	}
	return nil
}

// Role 本节点角色。
func (a *Agent) Role() Role { return RoleSlave }

// Messages 入站消息流。
func (a *Agent) Messages() <-chan domain.Message { return a.in }

// Connected 当前是否与 master 保持连接。
func (a *Agent) Connected() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn != nil
}

// Peers slave 侧没有成员表。
func (a *Agent) Peers() []Peer { return nil }

// Close 关闭。
func (a *Agent) Close() error {
	a.closeOnce.Do(func() {
		close(a.closed)
		a.clearConn()
	})
	return nil
}

func (a *Agent) setConn(c *peerConn) {
	a.mu.Lock()
	a.conn = c
	a.mu.Unlock()
}

func (a *Agent) clearConn() {
	a.mu.Lock()
	if a.conn != nil {
		a.conn.close()
		a.conn = nil
	}
	a.mu.Unlock()
}

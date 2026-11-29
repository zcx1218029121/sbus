package bus

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"trcb/internal/domain"
	"trcb/logger"

	"github.com/gorilla/websocket"
)

var hubLog = logger.WithField("Bus🚌", "hub")

// ErrPeerNotFound 目标节点不在线。
var ErrPeerNotFound = errors.New("bus: 目标节点不在线")

// Hub 是 master 侧：接受 slave 的出站连接，维护成员表，下发派发消息。
type Hub struct {
	opt Options
	up  websocket.Upgrader

	mu    sync.RWMutex
	peers map[domain.NodeID]*hubPeer

	in chan domain.Message

	// pending 等待结果的 dispatch：CorrID -> 结果通道
	pendingMu sync.Mutex
	pending   map[string]chan domain.ResultPayload

	closeOnce sync.Once
	closed    chan struct{}
}

type hubPeer struct {
	Peer
	conn *peerConn
}

// NewHub 创建 master。
func NewHub(opt Options) *Hub {
	if opt.Role == "" {
		opt.Role = RoleMaster
	}
	return &Hub{
		opt: opt,
		up: websocket.Upgrader{
			// 局域网内网部署；鉴权走 hello 里的共享密钥
			CheckOrigin: func(*http.Request) bool { return true },
		},
		peers:   make(map[domain.NodeID]*hubPeer),
		pending: make(map[string]chan domain.ResultPayload),
		in:      make(chan domain.Message, opt.queueSize()),
		closed:  make(chan struct{}),
	}
}

// Start 启动 hub 的后台协程。
//
// 总线连接复用主 HTTP 端口，路由 /api/bus/ws 由 gin 挂载后调用 Upgrade，
// 因此这里不自己开监听端口。
func (h *Hub) Start(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		_ = h.Close()
	}()
	go func() {
		<-h.closed
	}()
	hubLog.Infof("总线就绪（节点 %s，复用 HTTP 端口 %s）", h.opt.NodeID, "/api/bus/ws")
	return nil
}

// Upgrade 把 HTTP 连接升级为总线连接，并在后台完成握手与消息循环。
func (h *Hub) Upgrade(w http.ResponseWriter, r *http.Request) error {
	ws, err := h.up.Upgrade(w, r, nil)
	if err != nil {
		return err
	}
	go h.serve(ws, r.RemoteAddr)
	return nil
}

func (h *Hub) serve(ws *websocket.Conn, remote string) {
	c := newPeerConn(ws, h.opt.queueSize())
	defer c.close()

	// 1) 握手：第一条必须是 hello
	hello, err := c.read()
	if err != nil {
		return
	}
	if hello.Kind != domain.KindHello {
		hubLog.Warnf("%s 首条消息不是 hello，断开", remote)
		return
	}

	var hp domain.HelloPayload
	if err := json.Unmarshal(hello.Payload, &hp); err != nil {
		hubLog.Warnf("%s hello 解析失败: %v", remote, err)
		return
	}

	if !h.authOK(hp.Secret) {
		hubLog.Warnf("%s 总线密钥校验失败，拒绝加入", remote)
		_ = c.write(reply(h.opt.NodeID, hp.NodeID, domain.KindHello,
			domain.HelloAckPayload{OK: false, Msg: "总线密钥校验失败"}, ""))
		time.Sleep(200 * time.Millisecond)
		return
	}

	if hp.NodeID == "" {
		hubLog.Warnf("%s hello 缺少 nodeId", remote)
		return
	}

	// 2) 注册成员
	p := &hubPeer{
		Peer: Peer{
			ID:       hp.NodeID,
			Remote:   remote,
			Role:     hp.Role,
			Name:     hp.Name,
			Version:  hp.Version,
			State:    PeerOnline,
			LastSeen: time.Now(),
		},
		conn: c,
	}
	h.mu.Lock()
	if old, ok := h.peers[hp.NodeID]; ok {
		old.conn.close() // 同一节点重连，踢掉旧连接
	}
	h.peers[hp.NodeID] = p
	h.mu.Unlock()

	hubLog.Infof("节点加入: %s（%s）  来自 %s", hp.NodeID, hp.Role, remote)

	defer func() {
		h.mu.Lock()
		if cur, ok := h.peers[hp.NodeID]; ok && cur == p {
			delete(h.peers, hp.NodeID)
		}
		h.mu.Unlock()
		hubLog.Infof("节点离开: %s", hp.NodeID)
	}()

	_ = c.write(reply(h.opt.NodeID, hp.NodeID, domain.KindHello,
		domain.HelloAckPayload{OK: true, HeartbeatSec: int(h.opt.heartbeat().Seconds())}, ""))

	// 3) 消息循环
	for {
		m, err := c.read()
		if err != nil {
			return
		}
		p.LastSeen = time.Now()

		switch m.Kind {
		case domain.KindInventory:
			var inv domain.InventoryPayload
			if err := json.Unmarshal(m.Payload, &inv); err == nil {
				h.mu.Lock()
				p.Inventory = inv.Items
				h.mu.Unlock()
				hubLog.Infof("节点 %s 能力清单: %d 个模型", hp.NodeID, len(inv.Items))
			}
			continue

		case domain.KindHeartbeat:
			continue // LastSeen 已更新

		case domain.KindHello:
			continue

		case domain.KindResult:
			var rp domain.ResultPayload
			_ = json.Unmarshal(m.Payload, &rp)
			h.complete(m.CorrID, rp)
			continue
		}

		// telemetry / result 等交给业务
		select {
		case h.in <- m:
		case <-h.closed:
			return
		}
	}
}

// authOK 常量时间比较，避免时序侧信道。
func (h *Hub) authOK(got string) bool {
	// 没有配置密钥就一律拒绝：局域网内任何程序都能冒充从机接入，
	// 而接入方可以直接下发 dispatch 执行 Lua。装配层已经不允许
	// 空密钥启动总线，这里是第二道防线。
	if h.opt.Secret == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(h.opt.Secret)) == 1
}

// Send 发往指定节点；to 为空表示广播。
func (h *Hub) Send(ctx context.Context, to domain.NodeID, m domain.Message) error {
	if m.From == "" {
		m.From = h.opt.NodeID
	}
	if m.At.IsZero() {
		m.At = time.Now()
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	if to == "" {
		var failed []domain.NodeID
		for id, p := range h.peers {
			if !p.conn.write(m) {
				failed = append(failed, id)
			}
		}
		if len(failed) > 0 {
			return errors.New("bus: 部分节点发送失败")
		}
		return nil
	}

	p, ok := h.peers[to]
	if !ok {
		return ErrPeerNotFound
	}
	m.To = to
	if !p.conn.write(m) {
		return ErrPeerNotFound
	}
	return nil
}

// Role 本节点角色。
func (h *Hub) Role() Role { return RoleMaster }

// Messages 入站消息流。
func (h *Hub) Messages() <-chan domain.Message { return h.in }

// Peers 成员表快照。
func (h *Hub) Peers() []Peer {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]Peer, 0, len(h.peers))
	for _, p := range h.peers {
		out = append(out, p.Peer)
	}
	return out
}

// Close 关闭监听与全部连接。
func (h *Hub) Close() error {
	h.closeOnce.Do(func() {
		close(h.closed)
		h.mu.Lock()
		for _, p := range h.peers {
			p.conn.close()
		}
		h.peers = make(map[domain.NodeID]*hubPeer)
		h.mu.Unlock()
	})
	return nil
}

// reply 构造一条发给指定节点的消息。
func reply(from, to domain.NodeID, kind domain.Kind, payload any, corr string) domain.Message {
	raw, _ := json.Marshal(payload)
	return domain.Message{
		Kind:    kind,
		From:    from,
		To:      to,
		CorrID:  corr,
		At:      time.Now(),
		Payload: raw,
	}
}

// DefaultCallTimeout 一次远端步骤的默认超时。
const DefaultCallTimeout = 10 * time.Second

// Call 向指定节点派发一步并等待结果。
//
// 这是 master 侧"调度"的最小单元：workflow 的 Router 最终会落到这里。
func (h *Hub) Call(ctx context.Context, to domain.NodeID, dp domain.DispatchPayload,
	timeout time.Duration) (domain.ResultPayload, error) {

	if timeout <= 0 {
		timeout = DefaultCallTimeout
	}

	corr := newCorrID()
	ch := make(chan domain.ResultPayload, 1)

	h.pendingMu.Lock()
	h.pending[corr] = ch
	h.pendingMu.Unlock()

	defer func() {
		h.pendingMu.Lock()
		delete(h.pending, corr)
		h.pendingMu.Unlock()
	}()

	raw, err := json.Marshal(dp)
	if err != nil {
		return domain.ResultPayload{}, err
	}

	if err := h.Send(ctx, to, domain.Message{
		Kind:    domain.KindDispatch,
		CorrID:  corr,
		At:      time.Now(),
		Payload: raw,
	}); err != nil {
		return domain.ResultPayload{}, err
	}

	select {
	case rp := <-ch:
		return rp, nil
	case <-ctx.Done():
		return domain.ResultPayload{}, ctx.Err()
	case <-time.After(timeout):
		return domain.ResultPayload{}, errors.New("bus: 等待步骤结果超时")
	}
}

// complete 把结果交回等待中的 Call。
func (h *Hub) complete(corr string, rp domain.ResultPayload) {
	if corr == "" {
		return
	}
	h.pendingMu.Lock()
	ch, ok := h.pending[corr]
	h.pendingMu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- rp:
	default:
	}
}

var corrSeq uint64

// newCorrID 生成关联 ID。
func newCorrID() string {
	n := atomic.AddUint64(&corrSeq, 1)
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), n)
}

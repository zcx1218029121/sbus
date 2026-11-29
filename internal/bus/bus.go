// Package bus 实现局域网内多台 SBUS 盒子协同的"总线"。
//
// 拓扑是 master / slave：
//   - master 是调度器：跑编排、向 slave 派发步骤、汇总采集数据并统一北向；
//   - slave 只做南向：采集自己的设备、执行被派发的步骤，不监听任何端口。
//
// 连接方向是 **slave 主动出站连 master**（WebSocket，与 HTTP 同端口）。
// 这样 slave 不需要固定 IP、不需要开放端口，NAT / 防火墙 / 地址漂移问题
// 从根上消失；master 复用这条连接下发 dispatch。
//
// 所有消息都是 domain.Message —— 逻辑协议只有一种，编码方式属于 transport。
package bus

import (
	"context"
	"net/http"
	"time"

	"trcb/internal/domain"
)

// Role 节点角色。
type Role string

const (
	// RoleMaster 调度器：接受 slave 连接，派发步骤，汇总数据。
	RoleMaster Role = "master"
	// RoleSlave 执行器：只做南向，出站连 master。
	RoleSlave Role = "slave"
	// RoleStandalone 单机模式：不参与总线，保持旧行为。
	RoleStandalone Role = "standalone"
)

// Options 总线参数。
type Options struct {
	Role   Role
	NodeID domain.NodeID
	Name   string
	// MasterAddr slave 要连的 master，如 "192.168.1.10:9999"
	// 总线复用 master 的 HTTP 端口，不额外开端口。
	MasterAddr string
	// Secret 总线内共享密钥。
	Secret string
	// HeartbeatSec 心跳周期，默认 5 秒。
	HeartbeatSec int
	// QueueSize 单连接发送队列长度，默认 256。
	QueueSize int
	// ReconnectMin/Max slave 重连退避区间。
	ReconnectMin time.Duration
	ReconnectMax time.Duration
}

func (o Options) heartbeat() time.Duration {
	if o.HeartbeatSec <= 0 {
		return 5 * time.Second
	}
	return time.Duration(o.HeartbeatSec) * time.Second
}

func (o Options) queueSize() int {
	if o.QueueSize <= 0 {
		return 256
	}
	return o.QueueSize
}

func (o Options) reconnectRange() (time.Duration, time.Duration) {
	min := o.ReconnectMin
	if min <= 0 {
		min = time.Second
	}
	max := o.ReconnectMax
	if max <= 0 {
		max = 30 * time.Second
	}
	return min, max
}

// PeerState 成员在线状态。
type PeerState string

const (
	PeerOnline  PeerState = "online"
	PeerOffline PeerState = "offline"
)

// Peer 成员表里的一项（仅 master 维护）。
type Peer struct {
	ID        domain.NodeID   `json:"id"`
	Remote    string          `json:"remote"`
	Role      string          `json:"role"`
	Name      string          `json:"name,omitempty"`
	Version   string          `json:"version,omitempty"`
	State     PeerState       `json:"state"`
	LastSeen  time.Time       `json:"lastSeen"`
	Inventory []InventoryItem `json:"inventory,omitempty"`
}

// InventoryItem 成员持有的一项能力（模型）。
type InventoryItem = domain.InventoryItem

// Bus 总线端口。master 与 slave 共用同一套接口，行为按角色不同。
type Bus interface {
	// Start 启动（master 开始监听，slave 开始连接与重连）。
	Start(ctx context.Context) error
	// Send 发往指定节点；to 为空表示广播（仅 master 支持）。
	Send(ctx context.Context, to domain.NodeID, m domain.Message) error
	// Messages 收到的、需要业务处理的入站消息（telemetry/result/dispatch 等）。
	Messages() <-chan domain.Message
	// Role 本节点角色。
	Role() Role
	// Peers 成员表。slave 侧返回空。
	Peers() []Peer
	// Close 关闭。
	Close() error
}

// Upgrader 由 master 实现，用于把一条 HTTP 连接升级成总线连接。
type Upgrader interface {
	Upgrade(w http.ResponseWriter, r *http.Request) error
}

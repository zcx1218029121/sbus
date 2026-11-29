// Package north 是北向连接层。
//
// 分两层：
//
//	Gateway（会话）  有界队列、按序投递、失败退避、幂等、统计
//	Link（传输）     只管把一条消息发出去，MQTT 或 HTTP 回调
//
// app 层只知道"要发什么"（topic + bytes），不知道走哪种传输；
// 换传输只换 Link，Gateway 与上面的编排/上报代码不用动。
package north

import "context"

// State 传输层连接状态。
type State uint8

const (
	StateConnecting State = iota
	StateOnline
	StateBackoff
	StateClosed
)

func (s State) String() string {
	switch s {
	case StateConnecting:
		return "connecting"
	case StateOnline:
		return "online"
	case StateBackoff:
		return "backoff"
	case StateClosed:
		return "closed"
	default:
		return "unknown"
	}
}

// Link 最薄的一层传输端口。
//
// 它不知道"要不要重发""断线怎么缓冲"——那是 Gateway 的事。
type Link interface {
	// Name 传输名，如 mqtt / http
	Name() string
	// State 当前连接状态
	State() State
	// Start 建立连接 / 开始订阅
	Start(ctx context.Context) error
	// Send 发送一条消息。topic 由具体传输解释（MQTT 主题；HTTP 下通常被忽略）
	Send(ctx context.Context, topic string, payload []byte) error
	// Close 关闭连接
	Close(ctx context.Context) error
}

package uplink

import "context"

// Out 一条组装好的上行报文。
type Out struct {
	// Topic 目标主题/路径；空表示用通道默认
	Topic string
	// Payload 报文内容
	Payload []byte
}

// Sink 一个上报通道。
//
// 通道只负责"把它发出去"：MQTT、HTTP 回调、局域网总线都是 Sink。
// 队列、重试、断线缓存属于通道自己的事，不属于组装逻辑。
type Sink interface {
	// Name 通道名，用于日志与排障
	Name() string
	// Send 发送一条报文
	Send(ctx context.Context, topic string, payload []byte) error
}

// Router 决定一条报文该发往哪些通道。
//
// 现在配置上只启用一条通道，所以实现是"单通道"；
// 把接口留成复数，是为了以后同时发本地 HTTP 与云端 MQTT 时
// 只改路由与配置，不动组装与触发。
type Router interface {
	Route(ctx context.Context, msg Out) []Sink
}

// SingleRouter 只有一个通道时使用。
type SingleRouter struct {
	Sink Sink
}

// Route 实现 Router。
func (r SingleRouter) Route(_ context.Context, _ Out) []Sink {
	if r.Sink == nil {
		return nil
	}
	return []Sink{r.Sink}
}

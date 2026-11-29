package north

import (
	"sync"

	"trcb/model"

	"github.com/gin-gonic/gin"
)

// Switchable 是北向通道的稳定门面。
//
// 为什么需要它：编排引擎在启动时抓住 BranchChannel 的引用（recv 通道），
// 如果配置变更时直接替换 global.BranchChannel，引擎仍然指着旧的那个，
// 北向下发的任务就再也进不来。
//
// 所以对外只暴露这一个对象，内部指向哪个 Channel 可以随时替换；
// ReciveChan 返回的是构造时就固定下来的通道，所有 Channel 共用它。
type Switchable struct {
	mu sync.RWMutex
	// inner 当前生效的通道
	inner *Channel
	// in 稳定的接收通道（引擎持有它）
	in chan *model.MainBranch
}

// NewSwitchable 创建门面。
func NewSwitchable(buf int) *Switchable {
	if buf <= 0 {
		buf = 16
	}
	return &Switchable{in: make(chan *model.MainBranch, buf)}
}

// Recv 供 Channel 构造时复用。
func (s *Switchable) Recv() chan *model.MainBranch { return s.in }

// Set 切换到新的通道实现。
func (s *Switchable) Set(c *Channel) {
	s.mu.Lock()
	s.inner = c
	s.mu.Unlock()
}

// Current 当前通道（可能为 nil）。
func (s *Switchable) Current() *Channel {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inner
}

// Publish 数据上报。
func (s *Switchable) Publish(res any) error {
	if c := s.Current(); c != nil {
		return c.Publish(res)
	}
	return nil
}

// PublishTo 发到指定主题。
func (s *Switchable) PublishTo(topic string, payload []byte) error {
	if c := s.Current(); c != nil {
		return c.PublishTo(topic, payload)
	}
	return nil
}

// Notice 分支通知。
func (s *Switchable) Notice(payload []byte) error {
	if c := s.Current(); c != nil {
		return c.Notice(payload)
	}
	return nil
}

// ReciveChan 北向下发的任务流（永远返回同一个通道）。
func (s *Switchable) ReciveChan() chan *model.MainBranch { return s.in }

// Exec 注入一个任务。
func (s *Switchable) Exec(mb *model.MainBranch) {
	select {
	case s.in <- mb:
	default:
		gwLog.Warnf("接收队列已满，丢弃一条下发任务")
	}
}

// Mount 挂载到 HTTP。
func (s *Switchable) Mount(ctx *gin.Context) {
	if c := s.Current(); c != nil {
		c.Mount(ctx)
	}
}

// Inbound 传输层收到北向消息时调用（MQTT 订阅）。
func (s *Switchable) Inbound(topic string, payload []byte) {
	if c := s.Current(); c != nil {
		c.Inbound(topic, payload)
	}
}

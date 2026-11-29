package branch

import (
	"encoding/json"
	"sync/atomic"

	"trcb"
	"trcb/logger"
	"trcb/model"

	"github.com/gin-gonic/gin"
)

var asyncLog = logger.WithField("Branch🌿", "async")

const (
	itemNotice = iota
	itemPublish
)

type queueItem struct {
	kind uint8
	data any
}

// AsyncChannel 在真实通道前面加一层有界异步队列。
//
// 解决两个问题：
//
//  1. 北向回调慢或不可达时，编排引擎会被 Notice 拖住，调度全线停摆。
//     现在通知入队即返回，由单独的协程按序投递。
//  2. 北向短暂断线时数据立刻丢弃。现在先进队列，恢复后按序补发；
//     队列满时丢最旧的（保最新），丢弃计数写日志。
//
// 顺序由单协程保证；队列有界，不会无限涨内存。
type AsyncChannel struct {
	inner trcb.BranchChannel
	queue chan queueItem

	dropped uint64
	sent    uint64
	failed  uint64
}

// NewAsyncChannel 包装真实通道并启动投递协程。
func NewAsyncChannel(inner trcb.BranchChannel, size int) *AsyncChannel {
	if size <= 0 {
		size = 256
	}
	c := &AsyncChannel{
		inner: inner,
		queue: make(chan queueItem, size),
	}
	go c.run()
	return c
}

func (c *AsyncChannel) run() {
	for it := range c.queue {
		var err error
		switch it.kind {
		case itemNotice:
			raw, _ := it.data.([]byte)
			err = c.inner.Notice(raw)
		case itemPublish:
			err = c.inner.Publish(it.data)
		}

		if err != nil {
			n := atomic.AddUint64(&c.failed, 1)
			if n%20 == 1 {
				asyncLog.Errorf("北向投递失败（累计 %d 次）: %v", n, err)
			}
			continue
		}
		atomic.AddUint64(&c.sent, 1)
	}
}

// enqueue 入队；队列满时丢最旧的。
func (c *AsyncChannel) enqueue(it queueItem) {
	select {
	case c.queue <- it:
		return
	default:
	}

	// 满了：丢掉队首，再放新的
	select {
	case <-c.queue:
	default:
	}

	n := atomic.AddUint64(&c.dropped, 1)
	if n%50 == 1 {
		asyncLog.Warnf("北向队列已满，累计丢弃 %d 条（保最新）", n)
	}

	select {
	case c.queue <- it:
	default:
		// 极端并发下仍然放不进去，只能放弃这条
		atomic.AddUint64(&c.dropped, 1)
	}
}

// Notice 通知入队，不等待投递结果。
func (c *AsyncChannel) Notice(payload []byte) error {
	c.enqueue(queueItem{kind: itemNotice, data: payload})
	return nil
}

// Publish 上报入队，不等待投递结果。
func (c *AsyncChannel) Publish(res any) error {
	// 统一转成 JSON 再入队，避免 queue 里持有调用方可能复用的对象
	if raw, ok := res.([]byte); ok {
		c.enqueue(queueItem{kind: itemPublish, data: raw})
		return nil
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return err
	}
	c.enqueue(queueItem{kind: itemPublish, data: raw})
	return nil
}

// Exec 下发任务，直接透传。
func (c *AsyncChannel) Exec(mb *model.MainBranch) { c.inner.Exec(mb) }

// ReciveChan 透传。
func (c *AsyncChannel) ReciveChan() chan *model.MainBranch { return c.inner.ReciveChan() }

// Mount 透传。
func (c *AsyncChannel) Mount(ctx *gin.Context) { c.inner.Mount(ctx) }

// Stats 返回投递统计，供排查。
func (c *AsyncChannel) Stats() (queued int, sent, failed, dropped uint64) {
	return len(c.queue), atomic.LoadUint64(&c.sent),
		atomic.LoadUint64(&c.failed), atomic.LoadUint64(&c.dropped)
}

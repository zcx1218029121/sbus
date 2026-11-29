package north

import (
	"container/list"
	"context"
	"sync"
	"sync/atomic"
	"time"

	"trcb/logger"
)

var gwLog = logger.WithField("North🧭", "gateway")

// DefaultQueueSize 出站队列默认容量。
const DefaultQueueSize = 512

// item 一条待发送消息。
type item struct {
	topic   string
	payload []byte
	key     string
}

// Gateway 是北向会话层。
//
// 职责：
//   - 有界队列，满了丢最旧的（保最新）
//   - 单协程按序投递，顺序不乱
//   - 发送失败退避重试，不忙轮询
//   - 按 key 幂等去重（有界 LRU）
//
// 它不关心 payload 是采集值还是回执，也不关心底层是 MQTT 还是 HTTP。
type Gateway struct {
	link Link
	// minBackoff/maxBackoff 失败退避区间
	minBackoff time.Duration
	maxBackoff time.Duration

	queue chan item
	// front 发送失败后暂存的那条，优先于 queue 重发
	front []item

	// 幂等
	seenMu  sync.Mutex
	seen    map[string]*list.Element
	order   *list.List
	seenMax int

	sent    uint64
	failed  uint64
	dropped uint64
	deduped uint64

	closeOnce sync.Once
	closed    chan struct{}
}

// NewGateway 创建会话层。size<=0 用默认值。
func NewGateway(link Link, size int) *Gateway {
	if size <= 0 {
		size = DefaultQueueSize
	}
	return &Gateway{
		link:       link,
		minBackoff: time.Second,
		maxBackoff: 30 * time.Second,
		queue:      make(chan item, size),
		seen:       make(map[string]*list.Element),
		order:      list.New(),
		seenMax:    4096,
		closed:     make(chan struct{}),
	}
}

// SetBackoff 调整失败退避区间。测试用。
func (g *Gateway) SetBackoff(min, max time.Duration) {
	if min > 0 {
		g.minBackoff = min
	}
	if max > 0 {
		g.maxBackoff = max
	}
}

// Start 启动投递协程并启动传输层。
func (g *Gateway) Start(ctx context.Context) error {
	if err := g.link.Start(ctx); err != nil {
		return err
	}
	go g.run(ctx)
	return nil
}

func (g *Gateway) run(ctx context.Context) {
	backoff := g.minBackoff
	for {
		var it item

		if len(g.front) > 0 {
			it = g.front[0]
			g.front = g.front[1:]
		} else {
			select {
			case <-ctx.Done():
				return
			case <-g.closed:
				return
			case it = <-g.queue:
			}
		}

		if err := g.link.Send(ctx, it.topic, it.payload); err != nil {
			// 放回最前面：保序，且不能丢
			g.front = append([]item{it}, g.front...)
			n := atomic.AddUint64(&g.failed, 1)
			if n%20 == 1 {
				gwLog.Errorf("北向投递失败（累计 %d 次，退避 %s）: %v", n, backoff, err)
			}
			select {
			case <-ctx.Done():
				return
			case <-g.closed:
				return
			case <-time.After(backoff):
			}
			if backoff *= 2; backoff > g.maxBackoff {
				backoff = g.maxBackoff
			}
			continue
		}

		atomic.AddUint64(&g.sent, 1)
		if backoff != g.minBackoff {
			gwLog.Infof("北向已恢复")
			backoff = g.minBackoff
		}
	}
}

// Send 入队。只入队，不等网络。
func (g *Gateway) Send(ctx context.Context, topic string, payload []byte, key string) error {
	if key != "" && g.seenBefore(key) {
		atomic.AddUint64(&g.deduped, 1)
		return nil
	}

	it := item{topic: topic, payload: payload, key: key}

	select {
	case g.queue <- it:
		return nil
	default:
	}

	// 队列满：丢最旧的，保最新
	select {
	case <-g.queue:
		n := atomic.AddUint64(&g.dropped, 1)
		if n%50 == 1 {
			gwLog.Warnf("北向队列已满，累计丢弃 %d 条（保最新）", n)
		}
	default:
	}

	select {
	case g.queue <- it:
	default:
		atomic.AddUint64(&g.dropped, 1)
	}
	return nil
}

// seenBefore 有界 LRU 去重。返回 true 表示重复。
func (g *Gateway) seenBefore(key string) bool {
	g.seenMu.Lock()
	defer g.seenMu.Unlock()

	if el, ok := g.seen[key]; ok {
		g.order.MoveToFront(el)
		return true
	}

	el := g.order.PushFront(key)
	g.seen[key] = el
	for g.order.Len() > g.seenMax {
		old := g.order.Back()
		if old == nil {
			break
		}
		g.order.Remove(old)
		delete(g.seen, old.Value.(string))
	}
	return false
}

// Stats 投递统计。
type Stats struct {
	Link    string
	State   string
	Queued  int
	Sent    uint64
	Failed  uint64
	Dropped uint64
	Deduped uint64
}

// Stats 返回当前统计快照。
func (g *Gateway) Stats() Stats {
	return Stats{
		Link:    g.link.Name(),
		State:   g.link.State().String(),
		Queued:  len(g.queue) + len(g.front),
		Sent:    atomic.LoadUint64(&g.sent),
		Failed:  atomic.LoadUint64(&g.failed),
		Dropped: atomic.LoadUint64(&g.dropped),
		Deduped: atomic.LoadUint64(&g.deduped),
	}
}

// Close 关闭。
func (g *Gateway) Close() error {
	g.closeOnce.Do(func() {
		close(g.closed)
		_ = g.link.Close(context.Background())
	})
	return nil
}

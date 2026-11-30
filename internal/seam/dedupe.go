package seam

import (
	"sync"
	"time"
)

// Deduper 按业务键去重，防止同一条指令被执行两次。
//
// 为什么需要：北向是 at-least-once。回执在回程丢了，平台会重发同一条
// 指令；如果没有去重，开门/合闸这类动作就会执行两遍。
//
// 为什么不放在 session 里：平台可能在连接断开后重发，新连接是新会话，
// 会话级的去重就失效了。这里用进程级 + TTL，覆盖重连场景。
type Deduper struct {
	mu   sync.Mutex
	ttl  time.Duration
	max  int
	seen map[string]time.Time
}

// NewDeduper 创建去重器。ttl<=0 用 5 分钟，max<=0 用 4096 条。
func NewDeduper(ttl time.Duration, max int) *Deduper {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	if max <= 0 {
		max = 4096
	}
	return &Deduper{ttl: ttl, max: max, seen: map[string]time.Time{}}
}

// Seen 标记并判断：第一次见到返 false，重复见到返 true。
func (d *Deduper) Seen(key string) bool {
	now := time.Now()

	d.mu.Lock()
	defer d.mu.Unlock()

	if at, ok := d.seen[key]; ok && now.Sub(at) < d.ttl {
		return true
	}

	// 顺带清理过期项，避免长时间运行后 map 只增不减
	if len(d.seen) >= d.max {
		for k, at := range d.seen {
			if now.Sub(at) >= d.ttl {
				delete(d.seen, k)
			}
		}
		// 清完仍满：丢掉最早的一半，宁可少去重也不能涨爆内存
		if len(d.seen) >= d.max {
			n := 0
			for k := range d.seen {
				delete(d.seen, k)
				if n++; n >= d.max/2 {
					break
				}
			}
		}
	}

	d.seen[key] = now
	return false
}

// Reset 清空（测试用）。
func (d *Deduper) Reset() {
	d.mu.Lock()
	d.seen = map[string]time.Time{}
	d.mu.Unlock()
}

var globalDeduper = NewDeduper(5*time.Minute, 4096)

// Seen 进程级去重入口，脚本里用 seen("cmd:" .. msg.id)。
func Seen(key string) bool { return globalDeduper.Seen(key) }

// ResetDedupe 清空全局去重表（测试用）。
func ResetDedupe() { globalDeduper.Reset() }

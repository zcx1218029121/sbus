package initialize

import (
	"sync"
	"sync/atomic"
	"testing"

	"trcb/internal/domain"
)

// TestDispatchCacheSameKeyOnce 同一个幂等键只真正执行一次。
//
// 这是"从机已执行但结果回丢、master 重试"场景的核心保证：
// 没有它，写点位/合闸会被执行两遍。
func TestDispatchCacheSameKeyOnce(t *testing.T) {
	c := newDispatchCache(16)

	var calls int32
	fn := func() domain.ResultPayload {
		atomic.AddInt32(&calls, 1)
		return domain.ResultPayload{Status: 0, Payload: []byte(`{"ok":1}`)}
	}

	first := c.Do("run#1", fn)
	second := c.Do("run#1", fn)

	if calls != 1 {
		t.Fatalf("应只执行一次，实际 %d 次", calls)
	}
	if first.Status != second.Status {
		t.Fatalf("两次结果应一致: %d vs %d", first.Status, second.Status)
	}
}

// TestDispatchCacheConcurrent 并发重试也只执行一次（等首次结果，不各跑一遍）。
func TestDispatchCacheConcurrent(t *testing.T) {
	c := newDispatchCache(16)

	var calls int32
	release := make(chan struct{})
	fn := func() domain.ResultPayload {
		atomic.AddInt32(&calls, 1)
		<-release // 卡住，让后续请求真的并发到达
		return domain.ResultPayload{Status: 0}
	}

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Do("run#7", fn)
		}()
	}
	close(release)
	wg.Wait()

	if calls != 1 {
		t.Fatalf("并发重试应只执行一次，实际 %d 次", calls)
	}
}

// TestDispatchCacheDifferentKeys 不同步骤互不影响（不能被误判成重复）。
func TestDispatchCacheDifferentKeys(t *testing.T) {
	c := newDispatchCache(16)

	var calls int32
	fn := func() domain.ResultPayload {
		atomic.AddInt32(&calls, 1)
		return domain.ResultPayload{Status: 0}
	}

	c.Do("run#1", fn)
	c.Do("run#2", fn)
	c.Do("run#1#2", fn)

	if calls != 3 {
		t.Fatalf("不同键应各执行一次，实际 %d 次", calls)
	}
}

// TestDispatchCacheEmptyKey 没有幂等键（老版本 master）时照常执行，不误去重。
func TestDispatchCacheEmptyKey(t *testing.T) {
	c := newDispatchCache(16)

	var calls int32
	fn := func() domain.ResultPayload {
		atomic.AddInt32(&calls, 1)
		return domain.ResultPayload{Status: 0}
	}

	c.Do("", fn)
	c.Do("", fn)

	if calls != 2 {
		t.Fatalf("空键应每次都执行，实际 %d 次", calls)
	}
}

// TestDispatchCacheBounded 缓存有上限，不会无限增长。
func TestDispatchCacheBounded(t *testing.T) {
	c := newDispatchCache(4)
	for i := 0; i < 20; i++ {
		key := string(rune('a' + i))
		c.Do(key, func() domain.ResultPayload { return domain.ResultPayload{} })
	}
	if len(c.results) > 4 {
		t.Fatalf("缓存应被限制在 4 条，实际 %d", len(c.results))
	}
}

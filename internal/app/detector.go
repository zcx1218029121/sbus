package app

import (
	"sync"

	"trcb/internal/domain"
)

// ChangeDetector 是"只上送变化量"策略的实现，取代原 trcb.Barriers。
//
// 与 Barriers 的差异：
//   - 入参是 []domain.Reading（值），不是 []*Model（配置对象）——
//     北向策略不再绑死在南向模型结构上
//   - 没有 Reset 之外的副作用；影子存储是私有的
//   - 标量按数值比较，复杂值按规范化 JSON 比较（键顺序无关）
//
// 注意：这是**北向上报策略**，属于 app 层，不属于驱动层。
type ChangeDetector struct {
	mu     sync.Mutex
	shadow map[string]domain.Reading
}

func NewChangeDetector() *ChangeDetector {
	return &ChangeDetector{shadow: make(map[string]domain.Reading)}
}

func key(modelID, itemID string) string { return modelID + "\x00" + itemID }

// Diff 返回本次发生变化的取值。
//
// 第一次见到某个数据项时视为变化（与原 Barriers 行为一致），
// 这样上线后首轮能上送一次完整基线。
func (c *ChangeDetector) Diff(readings []domain.Reading) []domain.Reading {
	c.mu.Lock()
	defer c.mu.Unlock()

	changed := make([]domain.Reading, 0, len(readings))
	for _, r := range readings {
		k := key(r.ModelID, r.ItemID)
		old, seen := c.shadow[k]

		// 失败取值也要上报一次：北向需要知道设备掉线，而不是"一直没数据"。
		// 但连续相同的失败只报一次，避免每轮都刷屏。
		if !r.Quality.Good() {
			if seen && !old.Quality.Good() && old.Equal(r) {
				continue
			}
			changed = append(changed, r)
			c.shadow[k] = r
			continue
		}

		if !seen || !old.Equal(r) {
			changed = append(changed, r)
			c.shadow[k] = r
		}
	}
	return changed
}

// Reset 清空影子，下一轮会重新上送全量。
func (c *ChangeDetector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.shadow = make(map[string]domain.Reading)
}

// Size 当前影子数量，用于运维观测。
func (c *ChangeDetector) Size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.shadow)
}

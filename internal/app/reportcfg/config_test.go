package reportcfg

import (
	"sync"
	"testing"
)

// TestHolderHotUpdate 配置变更后立即读到新值，且并发安全。
func TestHolderHotUpdate(t *testing.T) {
	h := NewHolder(Settings{FullIntervalSec: 1, ChangeIntervalSec: 10, FullModels: []string{"a"}})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_ = h.Get()
			}
		}()
	}

	h.Set(Settings{FullIntervalSec: 5, ChangeIntervalSec: 2, FullModels: []string{"b", "c"}})
	wg.Wait()

	got := h.Get()
	if got.FullIntervalSec != 5 || got.ChangeIntervalSec != 2 {
		t.Fatalf("配置未更新: %+v", got)
	}
	if !got.HasModel("b") || got.HasModel("a") {
		t.Fatalf("模型范围不对: %v", got.FullModels)
	}
}

// TestGetReturnsCopy 外部修改返回值不能影响内部状态。
func TestGetReturnsCopy(t *testing.T) {
	h := NewHolder(Settings{FullModels: []string{"a"}})

	got := h.Get()
	got.FullModels[0] = "hacked"

	if h.Get().FullModels[0] != "a" {
		t.Fatal("Get 应返回副本")
	}
}

// TestHasModel 包含判断。
func TestHasModel(t *testing.T) {
	s := Settings{FullModels: []string{"m1", "m2"}}
	if !s.HasModel("m1") || s.HasModel("m3") {
		t.Fatal("HasModel 结果不对")
	}
	if (Settings{}).HasModel("any") {
		t.Fatal("空配置不应命中")
	}
}

// Package reportcfg 管理北向上报的节奏与范围。
//
// 原来这两项写死在 config.toml（Full.Interval / Full.Model / Mqtt.Interval），
// 改一次要重启；现在存库、页面可改、运行时热生效。
package reportcfg

import "sync"

// Settings 上报配置。
type Settings struct {
	// FullIntervalSec 全量上报间隔（秒），0 表示暂停全量上报
	FullIntervalSec uint `json:"fullIntervalSec"`
	// FullModels 需要全量上报的模型；其余模型走"变化上报"
	FullModels []string `json:"fullModels"`
	// ChangeIntervalSec 变化上报间隔（秒），0 表示关闭
	ChangeIntervalSec uint `json:"changeIntervalSec"`
	// Script 上报报文组装脚本。为空时使用内置的固定报文格式。
	Script string `json:"script"`
}

// Clone 复制一份，避免调用方拿到内部切片。
func (s Settings) Clone() Settings {
	out := s
	if s.FullModels != nil {
		out.FullModels = append([]string(nil), s.FullModels...)
	}
	return out
}

// HasModel 该模型是否属于全量上报范围。
func (s Settings) HasModel(id string) bool {
	for _, m := range s.FullModels {
		if m == id {
			return true
		}
	}
	return false
}

// Holder 并发安全的配置持有者。
//
// 上报协程每轮读一次，配置变更后下一轮立即生效，不需要重启或重建协程。
type Holder struct {
	mu sync.RWMutex
	v  Settings
}

// NewHolder 创建持有者。
func NewHolder(init Settings) *Holder {
	return &Holder{v: init.Clone()}
}

// Get 当前配置。
func (h *Holder) Get() Settings {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.v.Clone()
}

// Set 替换配置。
func (h *Holder) Set(s Settings) {
	h.mu.Lock()
	h.v = s.Clone()
	h.mu.Unlock()
}

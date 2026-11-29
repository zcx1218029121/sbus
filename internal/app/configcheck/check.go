// Package configcheck 校验物模型配置的唯一性约定。
//
// 刻意**只校验 ID**：
//
//   - 点位 ID 在模型内唯一
//   - 点位 ID 非空
//   - 模型 ID 非空
//
// 地址格式、寄存器区间、数据类型、倍率、计算点依赖关系等一律不校验。
// 协议层要兼容各家奇奇怪怪的非标实现（比如某些设备确实响应 0 号从站、
// 某些寄存器并非标准区间），这些语义只有驱动自己清楚，在配置层做假设
// 只会误杀合法配置。
//
// 唯一值得硬性保证的是 ID 唯一性：它不涉及协议，却是运行时的真实约束——
// deviceModel.pointMap[p.ID] 只保留最后一个，重复 ID 会让写入静默命中
// 其中一处，另一处永远失效，且现场极难定位。
package configcheck

import (
	"fmt"
	"sort"

	"trcb/conf"
)

// Level 问题级别。
type Level uint8

const (
	// LevelError 配置不满足唯一性约定。
	LevelError Level = iota
	// LevelWarn 预留；当前不产生告警。
	LevelWarn
)

func (l Level) String() string {
	if l == LevelWarn {
		return "warn"
	}
	return "error"
}

// Issue 一条校验结果。
type Issue struct {
	Level Level  `json:"level"`
	Code  string `json:"code"`
	Model string `json:"model,omitempty"`
	Item  string `json:"item,omitempty"`
	Field string `json:"field,omitempty"`
	Msg   string `json:"msg"`
}

// Report 校验报告。
type Report struct {
	Errors   int     `json:"errors"`
	Warnings int     `json:"warnings"`
	Issues   []Issue `json:"issues"`
}

// Options 校验参数。
type Options struct {
	// MaxIssues 最多返回多少条（0 表示不限）。
	// 计数始终完整，只有明细会被截断。
	MaxIssues int
}

// Validate 校验配置的 ID 唯一性。
func Validate(cfg *conf.Config, opt Options) Report {
	if cfg == nil {
		return Report{
			Errors: 1,
			Issues: []Issue{{Level: LevelError, Code: "CFG001", Msg: "配置为空"}},
		}
	}

	var issues []Issue

	ids := make([]string, 0, len(cfg.Model))
	for id := range cfg.Model {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, modelID := range ids {
		if modelID == "" {
			issues = append(issues, Issue{
				Level: LevelError, Code: "MODEL001",
				Msg: "存在模型 ID 为空的条目",
			})
		}

		points := cfg.Model[modelID].Points

		seen := make(map[string]int, len(points))
		for _, p := range points {
			seen[p.ID]++
		}

		reported := make(map[string]bool, len(seen))
		for _, p := range points {
			if p.ID == "" {
				issues = append(issues, Issue{
					Level: LevelError, Code: "PT001", Model: modelID, Field: "ID",
					Msg: fmt.Sprintf("存在点位 ID 为空的条目（Name=%q）", p.Name),
				})
				continue
			}
			if seen[p.ID] > 1 && !reported[p.ID] {
				reported[p.ID] = true
				issues = append(issues, Issue{
					Level: LevelError, Code: "PT002", Model: modelID, Item: p.ID, Field: "ID",
					Msg: fmt.Sprintf("点位 ID %q 在模型内重复 %d 次", p.ID, seen[p.ID]),
				})
			}
		}
	}

	rep := Report{Issues: issues, Errors: len(issues)}
	if opt.MaxIssues > 0 && len(rep.Issues) > opt.MaxIssues {
		rep.Issues = rep.Issues[:opt.MaxIssues]
	}
	return rep
}

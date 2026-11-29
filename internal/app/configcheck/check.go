// Package configcheck 校验物模型配置里"协议无关"的致命问题。
//
// 取舍原则只有一条：**不替协议做假设，但必须拦住根本跑不起来的配置。**
//
// 不校验（协议层要兼容各家非标实现，这些只有驱动自己清楚）：
//   - 地址格式、寄存器区间、从站号范围、字节序标记、645 DI 长度
//   - 倍率、上下限、步长、默认值
//   - 计算点表达式的依赖与环路
//   - 通道协议是否已注册（core.BuildDevices 已有明确 panic）
//
// 必须校验（与协议无关，且配置必然失效）：
//   - 点位 ID：非空 + 模型内唯一。运行时 pointMap[p.ID] 只保留最后一个，
//     重复会让写入静默命中其中一处，另一处永远失效。
//   - 模型引用的通道不存在：core.BuildDeviceModels 会**静默跳过**该模型，
//     整个模型不采集、不上报，且没有任何日志。
//   - 模型没有任何点位：永远不会产生数据。
//   - 点位既无 Address 也无 Ca：驱动不会请求它，也不会计算它，永远无值。
//   - Type / Act 越界：这两个是 trcb 自己的枚举，不是协议语义。
package configcheck

import (
	"fmt"
	"sort"

	"trcb"
	"trcb/conf"
)

// Level 问题级别。
type Level uint8

const (
	// LevelError 配置必然失效，启动门禁会拦截。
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
	// MaxIssues 最多返回多少条明细（0 表示不限）。
	// 计数始终完整，只有明细会被截断。
	MaxIssues int
}

// 点位合法取值：与 trcb.Type / trcb.Act 保持一致。
const (
	typeLast = uint(trcb.JsonArry) // 13
	actLast  = uint8(trcb.CanReadWrite)
)

// Validate 校验配置。
func Validate(cfg *conf.Config, opt Options) Report {
	if cfg == nil {
		return Report{
			Errors: 1,
			Issues: []Issue{{Level: LevelError, Code: "CFG001", Msg: "配置为空"}},
		}
	}

	var issues []Issue
	add := func(code, model, item, field, msg string) {
		issues = append(issues, Issue{
			Level: LevelError, Code: code, Model: model, Item: item, Field: field, Msg: msg,
		})
	}

	ids := make([]string, 0, len(cfg.Model))
	for id := range cfg.Model {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, modelID := range ids {
		model := cfg.Model[modelID]

		if modelID == "" {
			add("MODEL001", "", "", "", "存在模型 ID 为空的条目")
		}

		// 引用的通道必须存在，否则 core.BuildDeviceModels 会静默丢掉整个模型
		if _, ok := cfg.Devices[model.Device]; !ok {
			add("MODEL002", modelID, "", "device",
				fmt.Sprintf("模型 %q 引用的通道 %q 不存在，该模型的采集任务会被静默丢弃",
					modelID, model.Device))
		}

		if len(model.Points) == 0 {
			add("MODEL003", modelID, "", "points",
				fmt.Sprintf("模型 %q 没有任何点位，永远不会产生数据", modelID))
		}

		seen := make(map[string]int, len(model.Points))
		for _, p := range model.Points {
			seen[p.ID]++
		}
		reported := make(map[string]bool, len(seen))

		for _, p := range model.Points {
			if p.ID == "" {
				add("PT001", modelID, "", "ID",
					fmt.Sprintf("存在点位 ID 为空的条目（Name=%q）", p.Name))
			} else if seen[p.ID] > 1 && !reported[p.ID] {
				reported[p.ID] = true
				add("PT002", modelID, p.ID, "ID",
					fmt.Sprintf("点位 ID %q 在模型内重复 %d 次", p.ID, seen[p.ID]))
			}

			// 驱动只请求有 Address 的点位，只有 Ca 的才参与计算
			if p.Address == "" && p.Ca == "" {
				add("PT003", modelID, p.ID, "Address",
					fmt.Sprintf("点位 %q 既没有 Address 也没有 Ca，永远不会产生值", p.ID))
			}

			if uint(p.Type) > typeLast {
				add("PT004", modelID, p.ID, "Type",
					fmt.Sprintf("点位 %q 的类型 %d 超出范围 0-%d", p.ID, uint(p.Type), typeLast))
			}

			if uint8(p.Act) > actLast {
				add("PT005", modelID, p.ID, "Act",
					fmt.Sprintf("点位 %q 的 Act=%d 超出范围 0-2（0 只读 / 1 只写 / 2 读写）",
						p.ID, uint8(p.Act)))
			}
		}
	}

	rep := Report{Issues: issues, Errors: len(issues)}
	if opt.MaxIssues > 0 && len(rep.Issues) > opt.MaxIssues {
		rep.Issues = rep.Issues[:opt.MaxIssues]
	}
	return rep
}

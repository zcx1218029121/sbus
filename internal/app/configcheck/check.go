// Package configcheck 校验物模型配置。
//
// 它回答的问题只有一个：这份配置能不能被驱动正确执行。
// 现状是没有这道闸门——配置里已经存在的错误（重复点位 ID、寄存器地址
// 落在非法区间、计算点循环依赖）只会在现场表现为"某个点位一直是 0"。
//
// 本包是只读的：不修改配置、不落库、不触碰运行时，因此可以安全地
// 挂在 HTTP 上、也可以在部署前跑一遍。
//
// 协议的真实约束来自驱动实现，不是猜的：
//   - modbus 地址形如 slave!addr[!B|L[!writeFunc]]，addr 必须落在
//     mb.address2Funoffset 支持的四个区间内，否则该函数静默返回 (0,0)。
//   - 645 地址形如 deviceId!pointIdHex，pointId 按 16 进制解析。
package configcheck

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"trcb"
	"trcb/conf"
)

// Level 问题级别。
type Level uint8

const (
	// LevelError 该配置会导致点位不可用。
	LevelError Level = iota
	// LevelWarn 可疑但不一定致命。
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
	// Protocols 已注册的协议名。为空时跳过"协议是否支持"的检查。
	Protocols []string
	// MaxIssues 最多返回多少条（0 表示不限）。
	MaxIssues int
}

// 点位类型取值范围，与 trcb.Type 保持一致。
const (
	typeLastType   = uint(trcb.JsonArry) // 13
	typeFirstNamed = uint(trcb.Hex)      // 10：Hex 及之后都是非数值型
)

// modbus 地址区间，与 mb/modbus.go 的常量一一对应。
type addrRange struct {
	name     string
	min, max int64
}

var modbusRanges = []addrRange{
	{"Coil", 1, 65535},
	{"Input", 100001, 165535},
	{"InputRegister", 300001, 365535},
	{"HoldingRegister", 400001, 465535},
}

var (
	reModbusAddr = regexp.MustCompile(`^(\d+)!(\d+)(?:!([A-Za-z]))?(?:!(\d+))?$`)
	re645Addr    = regexp.MustCompile(`^([0-9A-Za-z]+)!([0-9A-Fa-f]+)$`)
	// 计算点表达式里对同模型点位的引用：dm['1#SOC'] 或 dm["1#SOC"]
	reCaRef = regexp.MustCompile(`dm\[\s*['"]([^'"]+)['"]\s*\]`)
)

// Validate 校验整份配置。
func Validate(cfg *conf.Config, opt Options) Report {
	var issues []Issue

	add := func(level Level, code, model, item, field, format string, args ...any) {
		issues = append(issues, Issue{
			Level: level,
			Code:  code,
			Model: model,
			Item:  item,
			Field: field,
			Msg:   fmt.Sprintf(format, args...),
		})
	}

	if cfg == nil {
		return Report{Errors: 1, Issues: []Issue{{Level: LevelError, Code: "CFG001", Msg: "配置为空"}}}
	}

	known := map[string]bool{}
	for _, p := range opt.Protocols {
		known[strings.ToLower(p)] = true
	}

	// ---- 通道 ----
	for id, dev := range cfg.Devices {
		if len(known) > 0 && !known[strings.ToLower(dev.P)] {
			add(LevelError, "CHN001", "", "", "Devices."+id+".P",
				"通道 %s 使用未注册的协议 %q", id, dev.P)
		}
		if dev.Address == "" && dev.Rtu.Name == "" {
			add(LevelWarn, "CHN002", "", "", "Devices."+id,
				"通道 %s 既没有 tcp 地址也没有串口名", id)
		}
	}

	// ---- 模型 ----
	for modelID, m := range cfg.Model {
		model := m
		model.ID = modelID

		if strings.TrimSpace(modelID) == "" {
			add(LevelError, "MODEL001", modelID, "", "", "模型 ID 为空")
		}

		dev, ok := cfg.Devices[model.Device]
		if !ok {
			add(LevelError, "MODEL002", modelID, "", "device",
				"模型 %s 引用的通道 %q 不存在", modelID, model.Device)
		}

		if len(model.Points) == 0 {
			add(LevelWarn, "MODEL003", modelID, "", "points", "模型 %s 没有任何点位", modelID)
		}

		// 点位 ID 唯一性
		seen := map[string]int{}
		for _, p := range model.Points {
			seen[p.ID]++
		}
		reportedDup := map[string]bool{}

		for _, p := range model.Points {
			if strings.TrimSpace(p.ID) == "" {
				add(LevelError, "PT001", modelID, "", "ID", "点位 ID 为空（Name=%q）", p.Name)
			} else if seen[p.ID] > 1 && !reportedDup[p.ID] {
				reportedDup[p.ID] = true
				add(LevelError, "PT002", modelID, p.ID, "ID",
					"点位 ID %q 在模型 %s 内重复 %d 次", p.ID, modelID, seen[p.ID])
			}

			if uint(p.Type) > typeLastType {
				add(LevelError, "PT003", modelID, p.ID, "Type",
					"点位 %s 的类型 %d 越界（允许 0-%d）", p.ID, p.Type, typeLastType)
			}

			switch p.Act {
			case trcb.CanRead, trcb.CanWrite, trcb.CanReadWrite:
			default:
				add(LevelError, "PT004", modelID, p.ID, "Act",
					"点位 %s 的 Act=%d 越界（0 只读 / 1 只写 / 2 读写）", p.ID, p.Act)
			}

			// 既没有地址也不计算：永远读不到东西
			if p.Address == "" && p.Ca == "" {
				add(LevelWarn, "PT005", modelID, p.ID, "Address",
					"点位 %s 既没有 Address 也没有 Ca，无法采集也无法计算", p.ID)
			}

			// 计算点不应该同时配地址
			if p.Address != "" && p.Ca != "" {
				add(LevelWarn, "PT006", modelID, p.ID, "Address",
					"点位 %s 同时配置了 Address 与 Ca，Ca 会覆盖采集值", p.ID)
			}

			// 倍率：数值型点位 Rate=0 会让取值恒为 0
			if p.Address != "" && p.Rate == 0 && isNumeric(p.Type) {
				add(LevelError, "PT007", modelID, p.ID, "Rate",
					"点位 %s 是数值型但 Rate=0，取值将恒为 0", p.ID)
			}

			if p.Address != "" && ok {
				switch strings.ToLower(dev.P) {
				case "modbus", "modbus-tcp", "modbus-ascii":
					if issue := checkModbusAddress(modelID, p.ID, p.Address); issue != nil {
						issue.Level = LevelError
						issues = append(issues, *issue)
					}
				case "645":
					if issue := check645Address(modelID, p.ID, p.Address); issue != nil {
						issue.Level = LevelError
						issues = append(issues, *issue)
					}
				default:
					add(LevelWarn, "PT008", modelID, p.ID, "Address",
						"协议 %q 没有地址校验规则，点位 %s 跳过检查", dev.P, p.ID)
				}
			}

			// 数值区间
			if p.Min != 0 || p.Max != 0 {
				if p.Min > p.Max {
					add(LevelError, "PT009", modelID, p.ID, "Min",
						"点位 %s 的 Min(%v) 大于 Max(%v)", p.ID, p.Min, p.Max)
				}
				if p.Default < p.Min || p.Default > p.Max {
					add(LevelWarn, "PT010", modelID, p.ID, "Default",
						"点位 %s 的默认值 %v 不在 [%v, %v] 内", p.ID, p.Default, p.Min, p.Max)
				}
			}
		}

		// 计算点依赖
		issues = append(issues, checkComputed(modelID, model.Points)...)
	}

	// ---- 全量上送 ----
	for _, id := range cfg.Full.Model {
		if _, ok := cfg.Model[id]; !ok {
			add(LevelError, "FULL001", id, "", "Full.Model",
				"Full.Model 引用了不存在的模型 %q（该模型将永远不会全量上送）", id)
		}
	}

	// 稳定排序，便于比对与展示
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Model != issues[j].Model {
			return issues[i].Model < issues[j].Model
		}
		if issues[i].Item != issues[j].Item {
			return issues[i].Item < issues[j].Item
		}
		if issues[i].Code != issues[j].Code {
			return issues[i].Code < issues[j].Code
		}
		return issues[i].Msg < issues[j].Msg
	})

	rep := Report{Issues: issues}
	for _, is := range issues {
		if is.Level == LevelError {
			rep.Errors++
		} else {
			rep.Warnings++
		}
	}
	if opt.MaxIssues > 0 && len(rep.Issues) > opt.MaxIssues {
		rep.Issues = rep.Issues[:opt.MaxIssues]
	}
	return rep
}

// checkModbusAddress 校验 modbus 地址。
func checkModbusAddress(modelID, itemID, addr string) *Issue {
	m := reModbusAddr.FindStringSubmatch(addr)
	if m == nil {
		return &Issue{
			Code: "PT011", Model: modelID, Item: itemID, Field: "Address",
			Msg: fmt.Sprintf("点位 %s 的 modbus 地址 %q 格式错误，期望 slave!addr[!B|L[!writeFunc]]", itemID, addr),
		}
	}

	slave, _ := strconv.ParseInt(m[1], 10, 64)
	if slave < 1 || slave > 247 {
		return &Issue{
			Code: "PT012", Model: modelID, Item: itemID, Field: "Address",
			Msg: fmt.Sprintf("点位 %s 的从站号 %d 超出 1-247", itemID, slave),
		}
	}

	raw, _ := strconv.ParseInt(m[2], 10, 64)
	if _, ok := modbusRangeOf(raw); !ok {
		return &Issue{
			Code: "PT013", Model: modelID, Item: itemID, Field: "Address",
			Msg: fmt.Sprintf("点位 %s 的寄存器地址 %d 不在任何合法区间（1-65535 / 100001-165535 / 300001-365535 / 400001-465535），驱动会静默返回功能码 0",
				itemID, raw),
		}
	}

	if m[3] != "" && m[3] != "B" && m[3] != "L" {
		return &Issue{
			Code: "PT014", Model: modelID, Item: itemID, Field: "Address",
			Msg: fmt.Sprintf("点位 %s 的字节序标记 %q 无效（只有 B / L 有效，其他值会被当作小端处理）", itemID, m[3]),
		}
	}

	return nil
}

func modbusRangeOf(raw int64) (string, bool) {
	for _, r := range modbusRanges {
		if raw >= r.min && raw <= r.max {
			return r.name, true
		}
	}
	return "", false
}

// check645Address 校验 645 地址。
func check645Address(modelID, itemID, addr string) *Issue {
	m := re645Addr.FindStringSubmatch(addr)
	if m == nil {
		return &Issue{
			Code: "PT015", Model: modelID, Item: itemID, Field: "Address",
			Msg: fmt.Sprintf("点位 %s 的 645 地址 %q 格式错误，期望 deviceId!pointIdHex", itemID, addr),
		}
	}
	if _, err := strconv.ParseInt(m[2], 16, 64); err != nil {
		return &Issue{
			Code: "PT016", Model: modelID, Item: itemID, Field: "Address",
			Msg: fmt.Sprintf("点位 %s 的数据项标识 %q 不是合法的十六进制", itemID, m[2]),
		}
	}
	if len(m[2]) != 8 {
		return &Issue{
			Level: LevelWarn,
			Code:  "PT017", Model: modelID, Item: itemID, Field: "Address",
			Msg: fmt.Sprintf("点位 %s 的数据项标识 %q 长度为 %d，645 的 DI 通常是 4 字节（8 位十六进制）",
				itemID, m[2], len(m[2])),
		}
	}
	return nil
}

// checkComputed 校验计算点的依赖与环路。
func checkComputed(modelID string, points []trcb.Point) []Issue {
	var issues []Issue

	computed := map[string]trcb.Point{}
	for _, p := range points {
		if p.Ca != "" {
			computed[p.ID] = p
		}
	}
	if len(computed) == 0 {
		return nil
	}

	// 依赖表：仅保留指向"同模型已存在的计算点"的边
	deps := map[string][]string{}
	for id, p := range computed {
		for _, ref := range caRefs(p.Ca) {
			if ref == id {
				issues = append(issues, Issue{
					Level: LevelError, Code: "PT018", Model: modelID, Item: id, Field: "Ca",
					Msg: fmt.Sprintf("计算点 %s 依赖自己", id),
				})
				continue
			}
			if _, ok := computed[ref]; ok {
				deps[id] = append(deps[id], ref)
				continue
			}
			// 引用了不存在的点位（可能是被删掉或拼错）
			if !containsPoint(points, ref) {
				issues = append(issues, Issue{
					Level: LevelError, Code: "PT019", Model: modelID, Item: id, Field: "Ca",
					Msg: fmt.Sprintf("计算点 %s 引用了不存在的点位 %q", id, ref),
				})
			}
		}
	}

	// 三色标记找环
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	reported := map[string]bool{}
	var stack []string

	var visit func(string)
	visit = func(id string) {
		color[id] = gray
		stack = append(stack, id)
		for _, next := range deps[id] {
			switch color[next] {
			case white:
				visit(next)
			case gray:
				// 找到环：从 stack 中截取
				cycle := append([]string{}, stack...)
				key := strings.Join(cycle, "->")
				if !reported[key] {
					reported[key] = true
					issues = append(issues, Issue{
						Level: LevelError, Code: "PT020", Model: modelID, Item: id, Field: "Ca",
						Msg: fmt.Sprintf("计算点存在循环依赖: %s -> %s", strings.Join(cycle, " -> "), next),
					})
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = black
	}

	ids := make([]string, 0, len(computed))
	for id := range computed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if color[id] == white {
			visit(id)
		}
	}

	return issues
}

func caRefs(ca string) []string {
	ms := reCaRef.FindAllStringSubmatch(ca, -1)
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m[1])
	}
	return out
}

func containsPoint(points []trcb.Point, id string) bool {
	for _, p := range points {
		if p.ID == id {
			return true
		}
	}
	return false
}

func isNumeric(t trcb.Type) bool {
	u := uint(t)
	return u < typeFirstNamed
}

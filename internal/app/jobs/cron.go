package jobs

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// schedule 触发方式。
type schedule struct {
	Trigger     string
	IntervalSec int
	Cron        string
}

// NextRun 计算下一次触发时间。ok=false 表示不再触发（手动模式或表达式无效）。
func NextRun(trigger string, intervalSec int, expr string, from time.Time) (time.Time, bool) {
	switch trigger {
	case "interval":
		if intervalSec <= 0 {
			return time.Time{}, false
		}
		return from.Add(time.Duration(intervalSec) * time.Second), true
	case "cron":
		spec, err := parseCron(expr)
		if err != nil {
			return time.Time{}, false
		}
		return spec.next(from)
	default:
		return time.Time{}, false
	}
}

// Validate 校验触发配置，返回给前端的错误信息。
func Validate(trigger string, intervalSec int, expr string) error {
	switch trigger {
	case "manual", "":
		return nil
	case "interval":
		// 下限 1 秒：调度器本身每秒扫一次，再低没有意义；
		// 原来卡 5 秒会让"上报节奏 1~4 秒"这类组合配不出来。
		if intervalSec < 1 {
			return fmt.Errorf("间隔不能小于 1 秒")
		}
		return nil
	case "cron":
		_, err := parseCron(expr)
		return err
	default:
		return fmt.Errorf("未知触发方式 %q（manual / interval / cron）", trigger)
	}
}

// cronSpec 五个字段的匹配位图。
type cronSpec struct {
	minute [60]bool
	hour   [24]bool
	dom    [32]bool // 1-31
	month  [13]bool // 1-12
	dow    [7]bool  // 0-6，0=周日
}

// parseCron 解析 5 段 cron：分 时 日 月 周。
//
// 支持 *、数字、区间 a-b、步长 */n 与 a/n、以及逗号列表。
// 不追求覆盖全部 cron 方言，够现场用即可。
func parseCron(expr string) (*cronSpec, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron 需要 5 段（分 时 日 月 周），实际 %d 段", len(fields))
	}

	spec := &cronSpec{}
	targets := []struct {
		name string
		max  int
		out  func(i int) *bool
		min  int
	}{
		{"分", 59, func(i int) *bool { return &spec.minute[i] }, 0},
		{"时", 23, func(i int) *bool { return &spec.hour[i] }, 0},
		{"日", 31, func(i int) *bool { return &spec.dom[i] }, 1},
		{"月", 12, func(i int) *bool { return &spec.month[i] }, 1},
		{"周", 6, func(i int) *bool { return &spec.dow[i] }, 0},
	}

	for idx, f := range fields {
		t := targets[idx]
		if err := fillField(f, t.min, t.max, t.out); err != nil {
			return nil, fmt.Errorf("%s字段 %q 无效: %w", t.name, f, err)
		}
	}
	return spec, nil
}

func fillField(field string, min, max int, set func(int) *bool) error {
	for _, part := range strings.Split(field, ",") {
		step := 1
		base := part

		if i := strings.Index(part, "/"); i >= 0 {
			base = part[:i]
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n <= 0 {
				return fmt.Errorf("步长无效")
			}
			step = n
		}

		lo, hi := min, max
		switch {
		case base == "*" || base == "":
			// 全范围
		case strings.Contains(base, "-"):
			seg := strings.SplitN(base, "-", 2)
			a, err1 := strconv.Atoi(seg[0])
			b, err2 := strconv.Atoi(seg[1])
			if err1 != nil || err2 != nil || a > b {
				return fmt.Errorf("区间无效")
			}
			lo, hi = a, b
		default:
			v, err := strconv.Atoi(base)
			if err != nil {
				return fmt.Errorf("不是数字")
			}
			lo, hi = v, v
		}

		if lo < min || hi > max {
			return fmt.Errorf("超出范围 %d-%d", min, max)
		}
		for v := lo; v <= hi; v += step {
			*set(v) = true
		}
	}
	return nil
}

// next 从 from 之后找下一个匹配的分钟。
//
// 逐分钟向前找，最多找一年；对现场这类秒级无关的定时足够。
func (c *cronSpec) next(from time.Time) (time.Time, bool) {
	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(1, 0, 0)

	for t.Before(limit) {
		if c.match(t) {
			return t, true
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, false
}

func (c *cronSpec) match(t time.Time) bool {
	if !c.minute[t.Minute()] || !c.hour[t.Hour()] || !c.month[int(t.Month())] {
		return false
	}

	// 日与周：都受限时按"或"处理（与常见 cron 实现一致）
	domOK := c.dom[t.Day()]
	dowOK := c.dow[int(t.Weekday())]
	domAny, dowAny := allSet(c.dom[:], 1), allSet(c.dow[:], 0)

	switch {
	case domAny && dowAny:
		return true
	case domAny:
		return dowOK
	case dowAny:
		return domOK
	default:
		return domOK || dowOK
	}
}

func allSet(set []bool, from int) bool {
	for i := from; i < len(set); i++ {
		if !set[i] {
			return false
		}
	}
	return true
}

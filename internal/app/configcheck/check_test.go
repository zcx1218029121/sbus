package configcheck_test

import (
	"strings"
	"testing"

	"trcb"
	"trcb/conf"
	"trcb/internal/app/configcheck"
)

func baseConfig() *conf.Config {
	return &conf.Config{
		Devices: map[string]conf.Device{
			"1": {P: "modbus", Rtu: conf.Rtu{Name: "/dev/ttyS0", Baud: 9600}},
			"2": {P: "645", Rtu: conf.Rtu{Name: "/dev/ttyS1", Baud: 2400}},
		},
		Model: map[string]trcb.Model{
			"m1": {
				Device: "1",
				Name:   "测试模型",
				Points: []trcb.Point{
					{ID: "p1", Name: "电压", Address: "1!400001!B!16", Type: trcb.Uint16, Rate: 0.1, Act: trcb.CanRead},
				},
			},
		},
	}
}

func codes(rep configcheck.Report) []string {
	out := make([]string, 0, len(rep.Issues))
	for _, is := range rep.Issues {
		out = append(out, is.Code)
	}
	return out
}

func mustHave(t *testing.T, rep configcheck.Report, code string) {
	t.Helper()
	for _, c := range codes(rep) {
		if c == code {
			return
		}
	}
	t.Fatalf("期望包含 %s，实际只有 %v", code, codes(rep))
}

func mustNotHave(t *testing.T, rep configcheck.Report, code string) {
	t.Helper()
	for _, c := range codes(rep) {
		if c == code {
			t.Fatalf("不应出现 %s（%v）", code, codes(rep))
		}
	}
}

// TestValidConfigHasNoIssues 基线：合法配置不应报错。
func TestValidConfigHasNoIssues(t *testing.T) {
	rep := configcheck.Validate(baseConfig(), configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("合法配置报了 %d 个错误: %v", rep.Errors, rep.Issues)
	}
}

// TestDuplicatePointID 覆盖现场真实问题：同一模型内点位 ID 重复。
func TestDuplicatePointID(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{
		ID: "p1", Name: "电压副本", Address: "1!400002!B!16", Type: trcb.Uint16, Rate: 0.1, Act: trcb.CanRead,
	})
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{})
	mustHave(t, rep, "PT002")

	// 只报一次
	n := 0
	for _, c := range codes(rep) {
		if c == "PT002" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("重复 ID 应只报 1 次，实际 %d 次", n)
	}
}

// TestModbusAddressOutOfRange 覆盖真实缺陷：
// 地址不在四个区间内时，address2Funoffset 静默返回 (0,0)。
func TestModbusAddressOutOfRange(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Address = "1!200000!B!16"
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{})
	mustHave(t, rep, "PT013")
}

// TestModbusAddressValidRanges 四个合法区间都不应报错。
func TestModbusAddressValidRanges(t *testing.T) {
	for _, addr := range []string{"1!1!B!16", "1!100001!B!16", "1!300001!B!16", "1!400001!B!16", "1!465535!L!6"} {
		cfg := baseConfig()
		m := cfg.Model["m1"]
		m.Points[0].Address = addr
		cfg.Model["m1"] = m
		rep := configcheck.Validate(cfg, configcheck.Options{})
		for _, c := range codes(rep) {
			if strings.HasPrefix(c, "PT01") && c != "PT010" {
				t.Fatalf("地址 %s 被误判为 %s", addr, c)
			}
		}
	}
}

func TestModbusAddressBadFormat(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Address = "400001" // 少了从站号
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT011")
}

func TestModbusSlaveOutOfRange(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Address = "300!400001!B!16"
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT012")
}

func TestModbusBadByteOrder(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Address = "1!400001!b!16" // 小写 b 会被静默当小端
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT014")
}

// Test645Address 覆盖另一种协议形态。
func Test645Address(t *testing.T) {
	cfg := &conf.Config{
		Devices: map[string]conf.Device{"2": {P: "645", Rtu: conf.Rtu{Name: "/dev/ttyS1"}}},
		Model: map[string]trcb.Model{
			"meter": {
				Device: "2",
				Points: []trcb.Point{
					{ID: "d1", Name: "正向有功", Address: "1!040F0102", Type: trcb.Float32, Rate: 1, Act: trcb.CanRead},
				},
			},
		},
	}
	rep := configcheck.Validate(cfg, configcheck.Options{})
	mustNotHave(t, rep, "PT015")
	mustNotHave(t, rep, "PT017")

	// 坏格式
	cfg.Model["meter"] = trcb.Model{Device: "2", Points: []trcb.Point{
		{ID: "d1", Name: "x", Address: "not-an-address", Type: trcb.Float32, Rate: 1},
	}}
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT015")
}

// TestComputedMissingRef 计算点引用了不存在的点位。
func TestComputedMissingRef(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{
		ID: "calc", Name: "派生", Type: trcb.Float32, Ca: "return dm['not-exist'] * 2",
	})
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT019")
}

// TestComputedCycle 计算点循环依赖。
func TestComputedCycle(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points,
		trcb.Point{ID: "a", Name: "A", Type: trcb.Float32, Ca: "return dm['b'] + 1"},
		trcb.Point{ID: "b", Name: "B", Type: trcb.Float32, Ca: "return dm['a'] + 1"},
	)
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT020")
}

// TestComputedSelfRef 自引用。
func TestComputedSelfRef(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{
		ID: "self", Name: "自引用", Type: trcb.Float32, Ca: "return dm['self'] + 1",
	})
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT018")
}

// TestMissingChannel 模型引用了不存在的通道。
func TestMissingChannel(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Device = "999"
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "MODEL002")
}

// TestRateZeroOnNumeric 数值型点位 Rate=0 会让取值恒为 0。
func TestRateZeroOnNumeric(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Rate = 0
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT007")
}

// TestTypeOutOfRange Type 允许 0-13。
func TestTypeOutOfRange(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Type = trcb.Type(99)
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT003")
}

// TestActOutOfRange Act 允许 0-2。
func TestActOutOfRange(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Act = trcb.Act(5)
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT004")
}

// TestFullModelReference 全量上送引用了不存在的模型。
func TestFullModelReference(t *testing.T) {
	cfg := baseConfig()
	cfg.Full.Model = []string{"m1", "ghost"}
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "FULL001")
}

// TestUnknownProtocol 通道使用未注册协议。
func TestUnknownProtocol(t *testing.T) {
	cfg := baseConfig()
	cfg.Devices["1"] = conf.Device{P: "iec61850", Rtu: conf.Rtu{Name: "/dev/ttyS0"}}
	rep := configcheck.Validate(cfg, configcheck.Options{
		Protocols: []string{"modbus", "645"},
	})
	mustHave(t, rep, "CHN001")
}

// TestMinGreaterThanMax 区间反了。
func TestMinGreaterThanMax(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Min = 100
	m.Points[0].Max = 10
	cfg.Model["m1"] = m
	mustHave(t, configcheck.Validate(cfg, configcheck.Options{}), "PT009")
}

// TestNilConfig 空配置不 panic。
func TestNilConfig(t *testing.T) {
	rep := configcheck.Validate(nil, configcheck.Options{})
	if rep.Errors != 1 {
		t.Fatalf("空配置应报 1 个错误，实际 %d", rep.Errors)
	}
}

// TestMaxIssuesLimit 结果条数上限。
func TestMaxIssuesLimit(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	for i := 0; i < 20; i++ {
		m.Points = append(m.Points, trcb.Point{
			ID: "dup", Name: "重复", Address: "bad", Type: trcb.Uint16, Rate: 1,
		})
	}
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{MaxIssues: 5})
	if len(rep.Issues) > 5 {
		t.Fatalf("Issues = %d, 期望 <= 5", len(rep.Issues))
	}
	// 但计数应是完整的
	if rep.Errors <= 5 {
		t.Fatalf("计数应在截断前统计，Errors = %d", rep.Errors)
	}
}

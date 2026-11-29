package configcheck_test

import (
	"testing"

	"trcb"
	"trcb/conf"
	"trcb/internal/app/configcheck"
)

func baseConfig() *conf.Config {
	return &conf.Config{
		Devices: map[string]conf.Device{
			"1": {P: "modbus", Rtu: conf.Rtu{Name: "/dev/ttyS0", Baud: 9600}},
		},
		Model: map[string]trcb.Model{
			"m1": {
				Device: "1",
				Name:   "测试模型",
				Points: []trcb.Point{
					{ID: "p1", Name: "电压", Address: "1!400001!B!16"},
					{ID: "p2", Name: "电流", Address: "1!400002!B!16"},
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

func wantCode(t *testing.T, rep configcheck.Report, code string) {
	t.Helper()
	for _, c := range codes(rep) {
		if c == code {
			return
		}
	}
	t.Fatalf("期望包含 %s，实际只有 %v", code, codes(rep))
}

// TestValidConfigHasNoIssues 基线。
func TestValidConfigHasNoIssues(t *testing.T) {
	rep := configcheck.Validate(baseConfig(), configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("合法配置报了 %d 个错误: %v", rep.Errors, rep.Issues)
	}
}

// TestNonStandardAddressIsAccepted 核心约束：校验器不碰协议语义。
// 再古怪的地址都必须放行——协议层要兼容各家非标实现。
func TestNonStandardAddressIsAccepted(t *testing.T) {
	weird := []string{
		"0!400302!B!16", // 0 号从站
		"1!200000!B!16", // 非常规寄存器区间
		"9!040F0102",    // 645 风格
		"随便什么字符串",       // 完全不是 modbus 地址
		"",              // 空地址（此时必须是计算点）
	}
	for _, addr := range weird {
		cfg := baseConfig()
		m := cfg.Model["m1"]
		m.Points[0].Address = addr
		if addr == "" {
			m.Points[0].Ca = "return 0" // 空地址的合法形态：计算点
		}
		cfg.Model["m1"] = m

		rep := configcheck.Validate(cfg, configcheck.Options{})
		if rep.Errors != 0 {
			t.Fatalf("地址 %q 不应被拦截: %v", addr, codes(rep))
		}
	}
}

// TestMissingChannel 模型引用的通道不存在 —— 整个模型会被静默丢弃。
func TestMissingChannel(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Device = "999"
	cfg.Model["m1"] = m

	wantCode(t, configcheck.Validate(cfg, configcheck.Options{}), "MODEL002")
}

// TestModelWithoutPoints 没有点位的模型永远不会产生数据。
func TestModelWithoutPoints(t *testing.T) {
	cfg := baseConfig()
	cfg.Model["empty"] = trcb.Model{Device: "1", Name: "空模型"}

	wantCode(t, configcheck.Validate(cfg, configcheck.Options{}), "MODEL003")
}

// TestPointWithoutAddressOrCa 既无地址也不计算 —— 永远无值。
func TestPointWithoutAddressOrCa(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{ID: "dead", Name: "死点位"})
	cfg.Model["m1"] = m

	wantCode(t, configcheck.Validate(cfg, configcheck.Options{}), "PT003")
}

// TestComputedPointWithoutAddressIsFine 只有 Ca 的点位是合法的。
func TestComputedPointWithoutAddressIsFine(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{
		ID: "calc", Name: "计算点", Ca: "return dm['p1'] * 2",
	})
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("计算点不应报错: %v", codes(rep))
	}
}

// TestDuplicatePointID 重复 ID 会让写入静默命中其中一处。
func TestDuplicatePointID(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{ID: "p1", Name: "电压副本", Address: "1!400003!B!16"})
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 1 {
		t.Fatalf("应报 1 个错误，实际 %d: %v", rep.Errors, codes(rep))
	}
	if rep.Issues[0].Model != "m1" || rep.Issues[0].Item != "p1" {
		t.Fatalf("定位信息不对: %+v", rep.Issues[0])
	}
}

// TestSameIDAcrossModelsIsAllowed 点位 ID 只在模型内唯一。
func TestSameIDAcrossModelsIsAllowed(t *testing.T) {
	cfg := baseConfig()
	cfg.Model["m2"] = trcb.Model{
		Device: "1",
		Points: []trcb.Point{{ID: "p1", Name: "另一个模型的同名点位", Address: "1!400010!B!16"}},
	}

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("跨模型同名 ID 不应报错: %v", codes(rep))
	}
}

// TestEmptyPointID 空 ID 会在 pointMap 里互相覆盖。
func TestEmptyPointID(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{ID: "", Name: "无名点位", Address: "1!400004!B!16"})
	cfg.Model["m1"] = m

	wantCode(t, configcheck.Validate(cfg, configcheck.Options{}), "PT001")
}

// TestEmptyModelID 空模型 ID。
func TestEmptyModelID(t *testing.T) {
	cfg := baseConfig()
	cfg.Model[""] = trcb.Model{
		Device: "1",
		Points: []trcb.Point{{ID: "q1", Address: "1!400005!B!16"}},
	}

	wantCode(t, configcheck.Validate(cfg, configcheck.Options{}), "MODEL001")
}

// TestTypeOutOfRange Type 是 trcb 自己的枚举，不是协议语义。
func TestTypeOutOfRange(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Type = trcb.Type(99)
	cfg.Model["m1"] = m

	wantCode(t, configcheck.Validate(cfg, configcheck.Options{}), "PT004")
}

// TestActOutOfRange Act 是 trcb 自己的枚举。
func TestActOutOfRange(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Act = trcb.Act(5)
	cfg.Model["m1"] = m

	wantCode(t, configcheck.Validate(cfg, configcheck.Options{}), "PT005")
}

// TestLastTypeAndActAreAllowed 边界值不能误杀。
func TestLastTypeAndActAreAllowed(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points[0].Type = trcb.JsonArry // 13，最后一个合法值
	m.Points[0].Act = trcb.CanReadWrite
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("边界值不应报错: %v", codes(rep))
	}
}

// TestNilConfig 空配置不 panic。
func TestNilConfig(t *testing.T) {
	wantCode(t, configcheck.Validate(nil, configcheck.Options{}), "CFG001")
}

// TestEmptyConfigNoPanic 没有模型时不 panic。
func TestEmptyConfigNoPanic(t *testing.T) {
	rep := configcheck.Validate(&conf.Config{}, configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("空模型表不应报错: %v", codes(rep))
	}
}

// TestMaxIssuesLimit 明细截断，计数完整。
func TestMaxIssuesLimit(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	for i := 0; i < 5; i++ {
		m.Points = append(m.Points, trcb.Point{ID: "dead", Name: "死点位"})
	}
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{MaxIssues: 2})
	if len(rep.Issues) != 2 {
		t.Fatalf("明细应截断为 2 条, 实际 %d", len(rep.Issues))
	}
	// dead 重复 5 次 -> PT002 一条；5 个点位都无地址无 Ca -> PT003 五条
	if rep.Errors != 6 {
		t.Fatalf("错误计数应为 6（1 重复 + 5 死点位）, 实际 %d: %v", rep.Errors, codes(rep))
	}
}

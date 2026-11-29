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

// TestValidConfigHasNoIssues 基线：ID 合法的配置不应报错。
func TestValidConfigHasNoIssues(t *testing.T) {
	rep := configcheck.Validate(baseConfig(), configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("合法配置报了 %d 个错误: %v", rep.Errors, rep.Issues)
	}
}

// TestNonStandardAddressIsAccepted 关键行为：
// 校验器不碰协议语义。再古怪的地址都不应被拦下。
func TestNonStandardAddressIsAccepted(t *testing.T) {
	weird := []string{
		"0!400302!B!16", // 0 号从站（非标实现可能存在）
		"1!200000!B!16", // 非法寄存器区间
		"随便什么字符串",       // 完全不是 modbus 地址
		"",              // 空地址（计算点或占位）
		"9!040F0102",    // 645 风格
	}
	for _, addr := range weird {
		cfg := baseConfig()
		m := cfg.Model["m1"]
		m.Points[0].Address = addr
		cfg.Model["m1"] = m

		rep := configcheck.Validate(cfg, configcheck.Options{})
		if rep.Errors != 0 {
			t.Fatalf("地址 %q 不应被校验拦截: %v", addr, codes(rep))
		}
	}
}

// TestDuplicatePointID 唯一真正要拦的问题。
func TestDuplicatePointID(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{
		ID: "p1", Name: "电压副本", Address: "1!400003!B!16",
	})
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 1 {
		t.Fatalf("应报 1 个错误，实际 %d: %v", rep.Errors, codes(rep))
	}
	if codes(rep)[0] != "PT002" {
		t.Fatalf("错误码 = %s, 期望 PT002", codes(rep)[0])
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
		Points: []trcb.Point{{ID: "p1", Name: "另一个模型的同名点位"}},
	}

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("跨模型同名 ID 不应报错: %v", codes(rep))
	}
}

// TestEmptyPointID 空 ID 必须拦下——它在 pointMap 里只会互相覆盖。
func TestEmptyPointID(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	m.Points = append(m.Points, trcb.Point{ID: "", Name: "无名点位"})
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 1 || codes(rep)[0] != "PT001" {
		t.Fatalf("应报 PT001, 实际: %v", codes(rep))
	}
}

// TestEmptyModelID 空模型 ID。
func TestEmptyModelID(t *testing.T) {
	cfg := baseConfig()
	cfg.Model[""] = trcb.Model{Device: "1"}

	rep := configcheck.Validate(cfg, configcheck.Options{})
	if rep.Errors != 1 || codes(rep)[0] != "MODEL001" {
		t.Fatalf("应报 MODEL001, 实际: %v", codes(rep))
	}
}

// TestNilConfig 空配置不 panic。
func TestNilConfig(t *testing.T) {
	rep := configcheck.Validate(nil, configcheck.Options{})
	if rep.Errors != 1 || codes(rep)[0] != "CFG001" {
		t.Fatalf("空配置应报 CFG001, 实际: %v", codes(rep))
	}
}

// TestMaxIssuesLimit 明细条数上限，但计数完整。
func TestMaxIssuesLimit(t *testing.T) {
	cfg := baseConfig()
	m := cfg.Model["m1"]
	for i := 0; i < 10; i++ {
		m.Points = append(m.Points, trcb.Point{ID: "dup", Name: "重复"})
	}
	cfg.Model["m1"] = m

	rep := configcheck.Validate(cfg, configcheck.Options{MaxIssues: 1})
	if len(rep.Issues) != 1 {
		t.Fatalf("明细应截断为 1 条, 实际 %d", len(rep.Issues))
	}
	if rep.Errors != 1 {
		t.Fatalf("错误计数应为 1（dup 只报一次）, 实际 %d", rep.Errors)
	}
}

// TestEmptyConfigNoPanic 没有模型时不 panic。
func TestEmptyConfigNoPanic(t *testing.T) {
	rep := configcheck.Validate(&conf.Config{}, configcheck.Options{})
	if rep.Errors != 0 {
		t.Fatalf("空模型表不应报错: %v", codes(rep))
	}
}

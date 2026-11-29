package initialize

import (
	"testing"

	"trcb"
	"trcb/global"
	"trcb/internal/domain"
)

// TestApplyTelemetryKeepsMeta 从机点位的 meta 必须在汇总后保留。
//
// 少了 meta，master 侧的分组（meta.type / meta.device / meta.g）和报文
// 脚本里的 meta 取值对从机点位全是空的 —— 实测就是从机数据上报出去
// 分组 id/name 是空串。
func TestApplyTelemetryKeepsMeta(t *testing.T) {
	global.GVA_STORE = &trcb.StatusStorageImpl{}

	applyTelemetry(domain.TelemetryPayload{
		ModelID: "meter",
		Name:    "电表",
		Points: []domain.TelemetryPoint{{
			ID:    "u",
			Name:  "Ua",
			Value: 220.5,
			Meta:  map[string]string{"type": "meter", "device": "1", "g": "A相"},
		}},
	})

	m, ok := global.GVA_STORE.Get("meter")
	if !ok {
		t.Fatal("汇总后应能取到模型")
	}
	if len(m.Points) != 1 {
		t.Fatalf("点位数 = %d", len(m.Points))
	}
	if got := m.Points[0].Meta["g"]; got != "A相" {
		t.Fatalf("meta.g = %q，期望 A相", got)
	}
	if got := m.Points[0].Meta["type"]; got != "meter" {
		t.Fatalf("meta.type = %q", got)
	}
}

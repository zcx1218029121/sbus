package north

import "testing"

// TestParsePointsTypes 上报点位可声明类型，留空按遥测浮点。
func TestParsePointsTypes(t *testing.T) {
	raw := []byte(`{"points":[
		{"ioa":16385,"value":100.5},
		{"ioa":16386,"value":1,"type":"single"},
		{"ioa":16387,"value":42,"type":"scaled"},
		{"ioa":16388,"value":0.5,"type":"normal"},
		{"ioa":16389,"value":7,"type":"MEASURE"}
	]}`)

	pts, err := parsePoints(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(pts) != 5 {
		t.Fatalf("点位数 = %d", len(pts))
	}

	want := []string{PointMeasure, PointSingle, PointScaled, PointNormal, PointMeasure}
	for i, p := range pts {
		if p.Kind != want[i] {
			t.Fatalf("第 %d 个类型 = %q，期望 %q", i, p.Kind, want[i])
		}
	}
	if pts[0].IOA != 16385 || pts[0].Value != 100.5 {
		t.Fatalf("第一个点位解析错: %+v", pts[0])
	}
}

// TestParsePointsUnknownType 未知类型要报错，不静默当遥测发。
func TestParsePointsUnknownType(t *testing.T) {
	if _, err := parsePoints([]byte(`{"points":[{"ioa":1,"value":1,"type":"nope"}]}`)); err == nil {
		t.Fatal("未知类型应报错")
	}
}

// TestParsePointsSkipZeroIOA IOA 为 0 的点位跳过（地址保留不用）。
func TestParsePointsSkipZeroIOA(t *testing.T) {
	pts, err := parsePoints([]byte(`{"points":[{"ioa":0,"value":1},{"ioa":5,"value":2}]}`))
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(pts) != 1 || pts[0].IOA != 5 {
		t.Fatalf("应跳过 IOA=0: %+v", pts)
	}
}

// TestParsePointsNoPoints 没有 points 字段时得到空集合，不报错也不上送。
//
// 上报脚本可能产出别的形状（比如给别的通道用的报文），
// 104 通道收到就静默跳过，不该让整个上报链路报错。
func TestParsePointsNoPoints(t *testing.T) {
	pts, err := parsePoints([]byte(`{"data":[]}`))
	if err != nil {
		t.Fatalf("不该报错: %v", err)
	}
	if len(pts) != 0 {
		t.Fatalf("应为空集合: %+v", pts)
	}
}

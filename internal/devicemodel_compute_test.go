package internal

import (
	"path/filepath"
	"strings"
	"testing"

	"trcb"
	"trcb/global"

	lua "github.com/yuin/gopher-lua"
)

// setupLuaPath 让测试能找到仓库里的 lua/ 运行库（resp.lua / json.lua）。
func setupLuaPath(t *testing.T) {
	t.Helper()
	dir, err := filepath.Abs("../lua")
	if err != nil {
		t.Fatalf("解析 lua 路径: %v", err)
	}
	global.LUA_PATH = "package.path = '" + dir + "/' .. [[/?.lua]] "
}

func runCompute(t *testing.T, defs []trcb.Point, readings []trcb.Point) []trcb.Point {
	t.Helper()
	setupLuaPath(t)

	l := lua.NewState()
	defer l.Close()
	l.PreloadModule("context", func(L *lua.LState) int {
		L.Push(L.NewTable())
		return 1
	})
	return computePoints(l, defs, readings)
}

// TestComputePointsUsesReadings 计算点必须能引用本轮采集值。
//
// 这是一个长期未被发现的缺陷：dm 从未被注入，所有 Ca 计算点都运行时报错、
// 取值恒为 0。此测试是它的回归守卫。
func TestComputePointsUsesReadings(t *testing.T) {
	defs := []trcb.Point{
		{ID: "raw1", Address: "1!400001!B!16"},
		{ID: "raw2", Address: "1!400002!B!16"},
		{ID: "sum", Ca: "return dm['raw1'] + dm['raw2']"},
	}
	readings := []trcb.Point{
		{ID: "raw1", Value: 1000},
		{ID: "raw2", Value: 1001},
	}

	got := runCompute(t, defs, readings)
	if len(got) != 1 {
		t.Fatalf("计算点数 = %d, 期望 1", len(got))
	}
	if got[0].ID != "sum" {
		t.Fatalf("点位 ID = %s", got[0].ID)
	}
	if got[0].Value != 2001 {
		t.Fatalf("sum = %v, 期望 2001（错误: %s）", got[0].Value, got[0].StrValue)
	}
	if got[0].StrValue != "" {
		t.Fatalf("不应有错误信息: %s", got[0].StrValue)
	}
}

// TestComputePointsChain 计算点之间可以互相引用（按定义顺序）。
func TestComputePointsChain(t *testing.T) {
	defs := []trcb.Point{
		{ID: "raw", Address: "1!400001!B!16"},
		{ID: "a", Ca: "return dm['raw'] * 2"},
		{ID: "b", Ca: "return dm['a'] + 1"},
	}
	readings := []trcb.Point{{ID: "raw", Value: 10}}

	got := runCompute(t, defs, readings)
	if len(got) != 2 {
		t.Fatalf("计算点数 = %d, 期望 2", len(got))
	}
	if got[0].Value != 20 {
		t.Fatalf("a = %v, 期望 20", got[0].Value)
	}
	if got[1].Value != 21 {
		t.Fatalf("b = %v, 期望 21（链式引用失败）", got[1].Value)
	}
}

// TestComputePointsErrorIsSurfaced 表达式出错时保留错误信息，不静默归零。
func TestComputePointsErrorIsSurfaced(t *testing.T) {
	defs := []trcb.Point{
		{ID: "bad", Ca: "return dm['not-exist'] + 1"},
	}

	got := runCompute(t, defs, nil)
	if len(got) != 1 {
		t.Fatalf("应返回 1 条（含错误信息）")
	}
	if got[0].Value != 0 {
		t.Fatalf("出错时取值应为 0, 实际 %v", got[0].Value)
	}
	if !strings.Contains(got[0].StrValue, "non-table") &&
		!strings.Contains(got[0].StrValue, "nil") {
		t.Fatalf("应记录 Lua 错误, 实际: %q", got[0].StrValue)
	}
}

// ---- 快照写入策略 ----

// TestOfflineModelKeepsLastValues 驱动真的返回 error 时保留最后已知值。
func TestOfflineModelKeepsLastValues(t *testing.T) {
	prev := &trcb.Model{
		ID:     "m1",
		Points: []trcb.Point{{ID: "p1", Value: 1000, Code: 0}},
		Status: statusOnline,
	}

	snap := offlineModel("m1", "冒烟", nil, prev)
	if snap == nil {
		t.Fatal("有历史数据时应写入离线快照")
	}
	if snap.Status != statusOffline {
		t.Fatalf("Status = %d, 期望离线(%d)", snap.Status, statusOffline)
	}
	if len(snap.Points) != 1 || snap.Points[0].Value != 1000 {
		t.Fatalf("最后已知值不应丢失: %+v", snap.Points)
	}
}

// TestOfflineModelFirstFailure 从未采到过数据时不要造一条空记录。
func TestOfflineModelFirstFailure(t *testing.T) {
	if snap := offlineModel("m1", "冒烟", nil, nil); snap != nil {
		t.Fatalf("没有历史数据时不应写入: %+v", snap)
	}
}

// TestMergeEmptyRoundKeepsPrev 空数据轮次即使被写入也不能丢数据。
func TestMergeEmptyRoundKeepsPrev(t *testing.T) {
	prev := []trcb.Point{{ID: "p1", Value: 1000}}

	got := mergePoints(prev, nil)
	if len(got) != 1 || got[0].Value != 1000 {
		t.Fatalf("空轮次不应改变快照: %+v", got)
	}

	got = mergePoints(prev, []trcb.Point{})
	if len(got) != 1 || got[0].Value != 1000 {
		t.Fatalf("空切片也不应改变快照: %+v", got)
	}
}

// TestStatusOf 模型状态由本轮读数的成功情况决定。
func TestStatusOf(t *testing.T) {
	cases := []struct {
		name     string
		readings []trcb.Point
		want     int32
	}{
		{"无读数", nil, statusOffline},
		{"全部成功", []trcb.Point{{ID: "a"}, {ID: "b"}}, statusOnline},
		{"全部失败", []trcb.Point{{ID: "a", Code: 1}, {ID: "b", Code: 2}}, statusOffline},
		{"部分成功", []trcb.Point{{ID: "a", Code: 1}, {ID: "b"}}, statusOnline},
	}
	for _, c := range cases {
		if got := statusOf(c.readings); got != c.want {
			t.Fatalf("%s: statusOf = %d, 期望 %d", c.name, got, c.want)
		}
	}
}

// TestMergeKeepsLastValueOnFailedPoint 驱动用 Code!=0 表示失败而不是返回 error。
//
// 这是"掉线值被清零"的成因：mb/device.go 的 doRead 读取失败时把点位
// 原样塞回结果集，Code 置非 0、Value 留 0。不合并就会把看板上的数值清零。
func TestMergeKeepsLastValueOnFailedPoint(t *testing.T) {
	prev := []trcb.Point{{ID: "p1", Value: 1000}, {ID: "p2", Value: 2000}}
	// p1 失败（Code=1, Value=0），p2 正常
	readings := []trcb.Point{
		{ID: "p1", Value: 0, Code: 1, StrValue: "NoConn err"},
		{ID: "p2", Value: 2001},
	}

	merged := mergePoints(prev, readings)
	byID := map[string]trcb.Point{}
	for _, p := range merged {
		byID[p.ID] = p
	}

	if byID["p1"].Value != 1000 {
		t.Fatalf("失败点应保留上次的值 1000, 实际 %v", byID["p1"].Value)
	}
	if byID["p1"].Code == 0 {
		t.Fatal("失败点的错误码应保留")
	}
	if byID["p2"].Value != 2001 {
		t.Fatalf("成功点应更新为 2001, 实际 %v", byID["p2"].Value)
	}
	if got := statusOf(readings); got != statusOnline {
		t.Fatalf("有成功点位时模型状态应在线, 实际 %d", got)
	}
}

// TestMergeAllFailedMarksOffline 全部失败 -> 模型状态离线，值全部保留。
func TestMergeAllFailedMarksOffline(t *testing.T) {
	prev := []trcb.Point{{ID: "p1", Value: 1000}, {ID: "p2", Value: 2000}}
	readings := []trcb.Point{
		{ID: "p1", Value: 0, Code: 1},
		{ID: "p2", Value: 0, Code: 1},
	}

	if got := statusOf(readings); got != statusOffline {
		t.Fatalf("全部失败应离线, 实际 %d", got)
	}

	want := map[string]float64{"p1": 1000, "p2": 2000}
	for _, p := range mergePoints(prev, readings) {
		if p.Value != want[p.ID] {
			t.Fatalf("%s 值 = %v, 期望 %v", p.ID, p.Value, want[p.ID])
		}
	}
}

// TestMergePartialRoundKeepsUntouchedPoints 本轮没涉及的点位不能丢。
//
// 点位进入慢队列退避后就不会出现在本轮读数里，直接整体替换会让它从看板消失。
func TestMergePartialRoundKeepsUntouchedPoints(t *testing.T) {
	prev := []trcb.Point{{ID: "fast", Value: 1}, {ID: "slow", Value: 99}}
	readings := []trcb.Point{{ID: "fast", Value: 2}} // 只有 fast 到期

	merged := mergePoints(prev, readings)
	if len(merged) != 2 {
		t.Fatalf("点位数 = %d, 期望 2（退避中的点位不应消失）", len(merged))
	}
	byID := map[string]trcb.Point{}
	for _, p := range merged {
		byID[p.ID] = p
	}
	if byID["fast"].Value != 2 {
		t.Fatalf("fast = %v, 期望 2", byID["fast"].Value)
	}
	if byID["slow"].Value != 99 {
		t.Fatalf("slow = %v, 期望保留 99", byID["slow"].Value)
	}
}

// TestMergeNewPointAppended 新出现的点位应追加进快照。
func TestMergeNewPointAppended(t *testing.T) {
	prev := []trcb.Point{{ID: "p1", Value: 1}}
	merged := mergePoints(prev, []trcb.Point{{ID: "p1", Value: 2}, {ID: "p2", Value: 3}})

	if len(merged) != 2 {
		t.Fatalf("点位数 = %d, 期望 2", len(merged))
	}
	if merged[0].ID != "p1" || merged[0].Value != 2 {
		t.Fatalf("已有位置应原地更新: %+v", merged[0])
	}
	if merged[1].ID != "p2" || merged[1].Value != 3 {
		t.Fatalf("新点位应追加: %+v", merged[1])
	}
}

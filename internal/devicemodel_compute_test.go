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

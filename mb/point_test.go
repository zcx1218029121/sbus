package mb

import (
	"testing"

	"trcb"
)

// TestQuantitySize 覆盖 Str / Hex / Arry 的读取长度来源。
//
// 背景：常量 sLen 的值是 "len"，但历史配置有 15 个点位照常量名写成了
// "sLen"，一直被静默忽略、按默认 48 字节读取。现在两种键都接受。
func TestQuantitySize(t *testing.T) {
	cases := []struct {
		name string
		typ  trcb.Type
		meta trcb.Meta
		want int
	}{
		{"Uint16", trcb.Uint16, nil, 1},
		{"Int32", trcb.Int32, nil, 2},
		{"Float32", trcb.Float32, nil, 2},
		{"未声明长度走默认", trcb.Str, nil, 24},
		{"规范键 len=16", trcb.Str, trcb.Meta{"len": "16"}, 8},
		{"旧键 sLen=16", trcb.Str, trcb.Meta{"sLen": "16"}, 8},
		{"Hex len=6", trcb.Hex, trcb.Meta{"len": "6"}, 3},
		{"Arry sLen=10", trcb.Arry, trcb.Meta{"sLen": "10"}, 5},
		{"len 优先于 sLen", trcb.Hex, trcb.Meta{"len": "8", "sLen": "16"}, 4},
		{"viper 小写化后的 slen", trcb.Str, trcb.Meta{"slen": "16"}, 8},
		{"大写 LEN", trcb.Str, trcb.Meta{"LEN": "16"}, 8},
		{"键含空白", trcb.Str, trcb.Meta{" sLen ": "16"}, 8},
		{"值含空白", trcb.Str, trcb.Meta{"len": " 16 "}, 8},
		{"非法值回退默认", trcb.Str, trcb.Meta{"len": "abc"}, 24},
		{"零值回退默认", trcb.Str, trcb.Meta{"len": "0"}, 24},
		{"负数回退默认", trcb.Str, trcb.Meta{"len": "-4"}, 24},
	}

	for _, c := range cases {
		p := &modbusPoint{Point: trcb.Point{Type: c.typ, Meta: c.meta}}
		if got := p.quantitySize(); got != c.want {
			t.Fatalf("%s: quantitySize = %d, 期望 %d", c.name, got, c.want)
		}
	}
}

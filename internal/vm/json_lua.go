package vm

import lua "github.com/yuin/gopher-lua"

// toLua 把解码后的 JSON 结构转成 Lua 值。
//
// 脚本入参原来只有字符串（req.mainParms 是 JSON 文本），
// 现在额外提供 req.main 这样的解码表，让脚本直接按下标取值。
func toLua(L *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(x)
	case float64:
		return lua.LNumber(x)
	case string:
		return lua.LString(x)
	case []any:
		t := L.NewTable()
		for i, item := range x {
			t.RawSetInt(i+1, toLua(L, item))
		}
		return t
	case map[string]any:
		t := L.NewTable()
		for k, item := range x {
			t.RawSetString(k, toLua(L, item))
		}
		return t
	default:
		return lua.LNil
	}
}

// fromLua 把 Lua 值转成 Go 结构，便于作为对象入参传给任务。
func fromLua(lv lua.LValue) any {
	switch lv.Type() {
	case lua.LTNil:
		return nil
	case lua.LTBool:
		return lua.LVAsBool(lv)
	case lua.LTNumber:
		return float64(lv.(lua.LNumber))
	case lua.LTString:
		return lv.String()
	case lua.LTTable:
		t := lv.(*lua.LTable)
		// 数组：连续数字键
		if maxN := t.MaxN(); maxN > 0 && maxN == t.Len() {
			arr := make([]any, 0, maxN)
			for i := 1; i <= maxN; i++ {
				arr = append(arr, fromLua(t.RawGetInt(i)))
			}
			return arr
		}
		obj := map[string]any{}
		t.ForEach(func(k, v lua.LValue) {
			obj[k.String()] = fromLua(v)
		})
		return obj
	default:
		return lv.String()
	}
}

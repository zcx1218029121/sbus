package vm

import (
	"errors"
	"time"
	"trcb"
	"trcb/global"

	lua "github.com/yuin/gopher-lua"
)

// lua 方法抽象
var ErrNoPayLoad = errors.New("no payload and path is nil")

type Fun struct {
	SignName string
	Des      string
	Payload  string
	Path     string
}

// 执行 回调 入参,出参
func (f *Fun) Do() error {
	l := lua.NewState()
	l.PreloadModule("model", Loader)
	defer l.Close()
	if f.Payload != "" {
		return l.DoString(f.Payload)
	} else if f.Path != "" {
		return l.DoFile(f.Path)
	}

	return ErrNoPayLoad
}
func NewFun(Payload string, path string) *Fun {
	return &Fun{Payload: Payload, Path: path}
}

func Loader(L *lua.LState) int {
	// register functions to the table
	mod := L.SetFuncs(L.NewTable(), exports)
	// returns the module
	L.Push(mod)
	return 1
}

var exports = map[string]lua.LGFunction{
	"getModel": getModel,
	// lua 脚本直接写入
	"write": write,
	// 堵塞检查值是否正常
	"check": check,
}

// 1 模型id
func getModel(L *lua.LState) int {
	key := L.Get(-1).String()
	model, ok := global.GVA_STORE.Get(key)
	if !ok {
		L.Push(L.NewTable())
	} else {
		tab := L.NewTable()
		tab.RawSet(lua.LString("name"), lua.LString(model.Name))
		tab.RawSet(lua.LString("id"), lua.LString(model.ID))
		tab.RawSet(lua.LString("device"), lua.LString(model.Device))
		arr := L.NewTable()
		for _, p := range model.Points {
			point := L.NewTable()
			point.RawSet(lua.LString("address"), lua.LString(p.Address))
			point.RawSet(lua.LString("name"), lua.LString(p.Name))
			point.RawSet(lua.LString("des"), lua.LString(p.Des))
			point.RawSet(lua.LString("value"), lua.LNumber(p.Value))
			point.RawSet(lua.LString("strValue"), lua.LString(p.StrValue))
			point.RawSet(lua.LString("type"), lua.LNumber(p.Type))
			point.RawSet(lua.LString("act"), lua.LNumber(p.Act))
			point.RawSet(lua.LString("rate"), lua.LNumber(p.Rate))
			arr.RawSet(lua.LString(p.ID), point)
		}
		tab.RawSet(lua.LString("points"), arr)
		L.Push(tab)
	}
	return 1
}

// 1 模型id
// 2 点位id
// 3 写入值
func write(L *lua.LState) int {
	mid := L.Get(1).String()
	pid := L.Get(2).String()
	value := lua.LVAsNumber(L.Get(3))
	if dm, ok := global.GVA_DMS.Get(mid); ok {
		_, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{trcb.Point{ID: pid, Value: float64(value)}}})
		if err != nil {
			L.Push(lua.LNumber(2))
		}
	} else {
		L.Push(lua.LNumber(1))
	}
	L.Push(lua.LNumber(0))
	return 1
}

//  1 模型id
//  2 点位id
//  3 预期的值
//  4 采集间隔
//  5 超时时间 传入0 表示无限等待
func check(L *lua.LState) int {
	mid := L.Get(1).String()
	pid := L.Get(2).String()
	exp := lua.LVAsNumber(L.Get(3))
	intv := lua.LVAsNumber(L.Get(4))
	out := lua.LVAsNumber(L.Get(5))
	dead := time.Now().Add(time.Second * time.Duration(out))
	for {
		if out > 0 {
			if time.Now().After(dead) {
				L.Push(lua.LNumber(2))
				return 1
			}
		}

		time.Sleep(time.Duration(intv) * time.Millisecond)
		model, ok := global.GVA_STORE.Get(mid)
		if !ok {
			L.Push(lua.LNumber(1))
			return 1
		}
		for _, v := range model.Points {
			if v.ID == pid {
				if v.Value == float64(exp) {
					L.Push(lua.LNumber(0))
					return 1
				}
			}
		}
	}
}

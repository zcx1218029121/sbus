// Package seam 是"接缝"：把任意报文格式与标准 JSON 互相转换。
//
// 南向协议驱动把设备字节翻译成点位（已在上游完成），这里负责北向的两端：
//
//	出站（上行）  标准 JSON  --脚本-->  平台报文
//	入站（控制）  平台报文  --脚本-->  标准 JSON
//
// 存在的理由：电网协议、平台私有协议这类东西，格式无穷无尽。
// 只要它们最终能变成 JSON，就能在这里用一段 Lua 接住，
// 上报与控制都不必为每种平台重新开发。
package seam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// Timeout 单段脚本的执行上限。转换不该做重活，超时直接判失败。
const Timeout = 300 * time.Millisecond

// Env 一次脚本调用的环境：发送目标与会话。
//
// 多通道时，同一条脚本由不同平台触发，回帧必须回到**来源通道**、
// 会话也必须是那条连接的。所以这两样不能放全局。
// Env 为零值时退回全局（单通道/上行组装的场景）。
type Env struct {
	Sender  Sender
	Session *Session
}

// JobRunner 按任务名触发一次执行，返回执行标识。
//
// 由装配层注入（seam 不能反向依赖 app/jobs，否则循环）。
// 装上之后，脚本里可以调用 runJob("夜间巡检", { cabinet = 3 })。
type JobRunner func(name string, params map[string]any) (string, error)

var jobRunner JobRunner

// SetJobRunner 安装任务触发钩子。传 nil 卸载。
func SetJobRunner(f JobRunner) { jobRunner = f }

// JobWaiter 触发并等待执行结束，返回执行结果摘要。
//
// 只用于"请求/应答型"入站：平台下发一帧，要等控制执行完才能回帧。
// 它在 app 层的入站处理里执行，不占用引擎的执行槽；
// 步骤脚本不提供这个入口（会死锁，见 jobs.Scheduler.WaitRun 注释）。
type JobWaiter func(name string, params map[string]any, timeout time.Duration) (map[string]any, error)

var jobWaiter JobWaiter

// SetJobWaiter 安装"触发并等待"钩子。传 nil 卸载。
func SetJobWaiter(f JobWaiter) { jobWaiter = f }

// Sender 把一条报文发出去（发到当前北向通道）。
//
// 用于握手/心跳这类必须在接缝就回的协议：平台问"你是谁"，脚本当场回设备编码，
// 不需要经过任务编排。
type Sender func(topic string, payload []byte) error

var sender Sender

// SetSender 安装发送钩子。传 nil 卸载。
func SetSender(f Sender) { sender = f }

// FrameType 协议声明的一种帧类型。
//
// 与南向的 ProtocolMeta 同一个思路：协议自己最清楚有哪些帧，
// 声明出来页面才能列出可写的 handler，不用手敲通道/kind。
type FrameType struct {
	// Kind 帧类型标识，拼成逻辑主题 通道/kind 用于匹配规则
	Kind string `json:"kind"`
	// Name 给人看的名字，如 "登录请求"
	Name string `json:"name"`
	// Desc 说明
	Desc string `json:"desc,omitempty"`
	// Input 交给脚本的入参形状
	Input string `json:"input,omitempty"`
	// Output 脚本可返回的内容
	Output string `json:"output,omitempty"`
}

// FrameDescriber 协议可以声明自己支持的帧类型。
//
// 没声明的协议只有一个 handler，脚本自己按报文内容分发。
type FrameDescriber interface {
	Codec
	Frames() []FrameType
}

// FramesOf 取协议声明的帧类型；没声明返回 nil。
func FramesOf(c Codec) []FrameType {
	if d, ok := c.(FrameDescriber); ok {
		return d.Frames()
	}
	return nil
}

// Out 一条要发出去的报文。
type Out struct {
	Topic   string
	Payload []byte
}

// Run 在受限环境里执行一段转换脚本，返回脚本的返回值（Go 结构）。
//
// 用默认预算（Timeout）。需要等任务结果的接缝脚本请用 RunWith 给更大预算。
func Run(script string, globals map[string]any) (any, error) {
	return run(script, globals, Timeout, Env{})
}

// RunWith 指定执行预算。
//
// 两种脚本的合理预算差很远：
//   - 上行组装/格式转换：几百毫秒，跑久了就是死循环
//   - 入站处理：可能 runJobWait 等任务跑完，要几秒到几十秒
//
// 用一个数去卡两种场景，不是把转换脚本放太宽，就是把等待脚本提前掐死。
func RunWith(script string, globals map[string]any, timeout time.Duration) (any, error) {
	return run(script, globals, timeout, Env{})
}

// RunIn 指定环境执行。多通道的入站处理用它把回帧与会话绑定到来源通道。
func RunIn(script string, globals map[string]any, timeout time.Duration, env Env) (any, error) {
	return run(script, globals, timeout, env)
}

func run(script string, globals map[string]any, timeout time.Duration, env Env) (any, error) {
	if strings.TrimSpace(script) == "" {
		return nil, errors.New("脚本为空")
	}

	L := lua.NewState()
	defer L.Close()

	for k, v := range globals {
		L.SetGlobal(k, toLua(L, v))
	}

	senderFn := sender
	if env.Sender != nil {
		senderFn = env.Sender
	}

	// 接缝脚本也能触发任务：协议帧 -> 一次可编排的控制
	if jobRunner != nil {
		L.SetGlobal("runJob", L.NewFunction(jobFunc))
	}
	if jobWaiter != nil {
		L.SetGlobal("runJobWait", L.NewFunction(jobWaitFunc))
	}
	if senderFn != nil {
		L.SetGlobal("send", L.NewFunction(func(L *lua.LState) int {
			return sendWith(L, senderFn)
		}))
	}
	// 连接级会话：握手/鉴权状态跨帧保留
	if env.Session != nil {
		pushSessionObj(L, env.Session)
	} else {
		pushSession(L)
	}

	// 进程级去重：平台重发同一条指令时不要执行两遍
	L.SetGlobal("seen", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		L.Push(lua.LBool(Seen(key)))
		return 1
	}))

	if timeout <= 0 {
		timeout = Timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	L.SetContext(ctx)

	if err := L.DoString(script); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("脚本执行超时")
		}
		return nil, err
	}

	lv := L.Get(-1)
	if lv == nil || lv == lua.LNil || lv == lua.LFalse {
		return nil, nil
	}
	return fromLua(lv), nil
}

// RunOut 执行出站转换，返回若干条待发送报文。
//
// 脚本返回 { topic=..., data=... } 或其数组；返回 nil 表示不发。
func RunOut(script string, globals map[string]any) ([]Out, error) {
	v, err := Run(script, globals)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}

	var out []Out
	for _, item := range flatten(v) {
		obj, ok := item.(map[string]any)
		if !ok {
			// 脚本直接返回了报文内容：没有主题，交给调用方的默认主题
			out = append(out, Out{Payload: mustJSON(item)})
			continue
		}

		topic, _ := obj["topic"].(string)
		data, hasData := obj["data"]
		if !hasData {
			data = obj // 没写 data 就把整个返回值当报文
		}
		out = append(out, Out{Topic: topic, Payload: mustJSON(data)})
	}
	return out, nil
}

// Decode 把原始字节解成通用结构交给脚本。非 JSON 时返回原文。
func Decode(raw []byte) any {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return v
}

// NormalizeTask 修正常见的空表歧义。
//
// Lua 里 `Branch = {}` 是空表，无法与空对象区分；而标准任务的 Branch 是数组。
// 不修正的话，脚本写 `Branch = {}` 会在反序列化时报
// "cannot unmarshal object into []*model.ForkBranch"。
func NormalizeTask(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if b, exists := m["Branch"]; exists {
		if obj, isMap := b.(map[string]any); isMap && len(obj) == 0 {
			m["Branch"] = []any{}
		}
	}
	return m
}

func toLua(L *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(x)
	case float64:
		return lua.LNumber(x)
	case int:
		return lua.LNumber(x)
	case int64:
		return lua.LNumber(x)
	case uint:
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
		return lua.LString(fmt.Sprint(v))
	}
}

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
		maxN := t.MaxN()
		if maxN > 0 && maxN == t.Len() {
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

// flatten 把返回值拆成若干条（脚本可以直接返回数组）。
func flatten(v any) []any {
	arr, ok := v.([]any)
	if !ok {
		return []any{v}
	}
	return arr
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return b
}

// Plain 把任意 Go 结构转成 JSON 通用结构（map/slice/基础类型）。
//
// toLua 只认 map[string]any 与 []any；直接传结构体切片的会掉进兜底分支
// 变成字符串。交给脚本的数据先过一遍这里，脚本里才能正常按下标取值。
func Plain(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// jobFunc 链接缝与任务定义。
//
//	runJob("夜间巡检", { cabinet = 3 })   -> seq
//	runJob("夜间巡检")                    -> seq
//
// 失败返回 nil + 错误信息，脚本可据此 abort 或改写处理方式。
func jobFunc(L *lua.LState) int {
	name := L.CheckString(1)

	params := map[string]any{}
	if L.GetTop() >= 2 {
		if t, ok := L.Get(2).(*lua.LTable); ok {
			t.ForEach(func(k, v lua.LValue) {
				params[k.String()] = fromLua(v)
			})
		}
	}

	seq, err := jobRunner(name, params)
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(lua.LString(seq))
	return 1
}

// jobWaitFunc 触发一个任务并等它执行结束。
//
//	local r = runJobWait("开门", { cabinet = 3 }, 8000)
//	-- r = { seq = "...", code = 0, done = true }
//
// 第四个参数是可选的 Lua 回调，执行结束后先回调再把结果返回给脚本：
//
//	runJobWait("开门", { cabinet = 3 }, 8000, function(r)
//	  if r.code ~= 0 then error("开门失败") end
//	end)
//
// 超时或任务不存在返回 nil + 错误信息。
func jobWaitFunc(L *lua.LState) int {
	name := L.CheckString(1)

	params := map[string]any{}
	if t, ok := L.Get(2).(*lua.LTable); ok {
		t.ForEach(func(k, v lua.LValue) {
			params[k.String()] = fromLua(v)
		})
	}

	timeout := 10 * time.Second
	if L.GetTop() >= 3 && L.Get(3).Type() == lua.LTNumber {
		timeout = time.Duration(float64(lua.LVAsNumber(L.Get(3))) * float64(time.Millisecond))
	}

	var onDone *lua.LFunction
	if L.GetTop() >= 4 {
		if f, ok := L.Get(4).(*lua.LFunction); ok {
			onDone = f
		}
	}

	res, err := jobWaiter(name, params, timeout)
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}

	table := toLua(L, res)
	if onDone != nil {
		L.Push(onDone)
		L.Push(table)
		if cerr := L.PCall(1, 0, nil); cerr != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString("回调执行失败: " + cerr.Error()))
			return 2
		}
	}

	L.Push(table)
	return 1
}

// sendFunc 从接缝直接把一条报文发出去。
//
//	send("grid/reply", { device = "WJ-01", ok = true })   指定主题（TCP 下即帧类型）
//	send({ device = "WJ-01" })                            用通道默认主题
//	send("grid/reply", "RAW-0123")                        字符串按原样发，不套 JSON
//
// 失败返回 nil + 错误信息。
func sendFunc(L *lua.LState) int { return sendWith(L, sender) }

func sendWith(L *lua.LState, snd Sender) int {
	topic := ""
	var data lua.LValue
	if L.GetTop() >= 2 && L.Get(1).Type() == lua.LTString {
		topic = L.Get(1).String()
		data = L.Get(2)
	} else {
		data = L.Get(1)
	}
	if data == nil {
		L.Push(lua.LNil)
		L.Push(lua.LString("send: 缺少报文内容"))
		return 2
	}

	var payload []byte
	if data.Type() == lua.LTString {
		// 字符串按原样发：私有协议经常要回非 JSON 的定长报文
		payload = []byte(data.String())
	} else {
		payload = mustJSON(fromLua(data))
	}

	if err := snd(topic, payload); err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(lua.LTrue)
	return 1
}

package north

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"trcb/model"

	lua "github.com/yuin/gopher-lua"
)

// 方向。
const (
	DirIn  = "in"
	DirOut = "out"
)

// ScriptTimeout 适配脚本的执行上限。转换不该做重活，超时直接判失败。
const ScriptTimeout = 300 * time.Millisecond

// Rule 一条主题适配规则。
type Rule struct {
	Topic   string
	Script  string
	Enabled bool
}

// Adapter 北向报文适配器。
//
//	入站：平台报文（任意格式） --脚本--> 标准报文（model.MainBranch）
//	出站：标准报文           --脚本--> 平台报文（可多条、可改主题）
//
// 与南向的协议驱动对称：南向把设备字节翻译成点位，北向把平台报文翻译成任务。
type Adapter struct {
	in  []Rule
	out []Rule
}

// NewAdapter 由规则构建适配器。
func NewAdapter(in, out []Rule) *Adapter {
	return &Adapter{in: in, out: out}
}

// InboundTopics 需要订阅的全部入站主题。
func (a *Adapter) InboundTopics() []string {
	if a == nil {
		return nil
	}
	out := make([]string, 0, len(a.in))
	for _, r := range a.in {
		if r.Enabled && strings.TrimSpace(r.Topic) != "" {
			out = append(out, r.Topic)
		}
	}
	return out
}

// Inbound 把平台报文转换成标准任务。
//
// 返回 ok=false 表示这条消息不该被处理（无匹配规则、脚本丢弃、或转换失败）。
func (a *Adapter) Inbound(topic string, payload []byte) (*model.MainBranch, bool, error) {
	if a == nil || len(a.in) == 0 {
		// 没有配置入站规则：按旧行为直接解析
		var mb model.MainBranch
		if err := json.Unmarshal(payload, &mb); err != nil {
			return nil, false, err
		}
		return &mb, true, nil
	}

	rule, ok := a.matchIn(topic)
	if !ok {
		return nil, false, fmt.Errorf("没有匹配 %q 的入站规则", topic)
	}

	// 先把平台报文解成通用结构交给脚本，脚本未必产出 JSON
	var msg any
	if err := json.Unmarshal(payload, &msg); err != nil {
		msg = string(payload) // 非 JSON 就把原文给脚本
	}

	lv, err := runScript(rule.Script, map[string]any{
		"topic": topic,
		"msg":   msg,
		"raw":   string(payload),
	})
	if err != nil {
		return nil, false, fmt.Errorf("入站适配脚本出错: %w", err)
	}

	// nil / false：脚本明确表示不处理
	if lv == nil || lv == lua.LNil || lv == lua.LFalse {
		return nil, false, errors.New("适配脚本丢弃了这条消息")
	}

	raw, err := json.Marshal(normalizeTask(fromLuaValue(lv)))
	if err != nil {
		return nil, false, fmt.Errorf("适配结果无法序列化: %w", err)
	}

	var mb model.MainBranch
	if err := json.Unmarshal(raw, &mb); err != nil {
		return nil, false, fmt.Errorf("适配结果不是标准任务: %w", err)
	}
	return &mb, true, nil
}

// normalizeTask 修正常见的空表歧义。
//
// Lua 里 `Branch = {}` 是空表，无法与空对象区分；而标准任务的 Branch 是数组。
// 不修正的话，脚本写 `Branch = {}` 会在反序列化时报
// "cannot unmarshal object into []*model.ForkBranch"。
func normalizeTask(v any) any {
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

// OutMessage 一条出站消息。
type OutMessage struct {
	Topic   string
	Payload []byte
}

// Outbound 把标准报文转换成平台格式。
//
// kind: "report"（采集上报）或 "notice"（分支通知）。
// 返回为空表示没有匹配规则，由调用方回退到默认主题。
func (a *Adapter) Outbound(kind string, standard []byte) ([]OutMessage, error) {
	if a == nil || len(a.out) == 0 {
		return nil, nil
	}

	var msg any
	if err := json.Unmarshal(standard, &msg); err != nil {
		msg = string(standard)
	}

	var out []OutMessage
	for _, r := range a.out {
		if !r.Enabled {
			continue
		}

		lv, err := runScript(r.Script, map[string]any{
			"kind": kind,
			"msg":  msg,
			"raw":  string(standard),
		})
		if err != nil {
			return nil, fmt.Errorf("出站适配脚本出错: %w", err)
		}
		if lv == nil || lv == lua.LNil || lv == lua.LFalse {
			continue // 这条规则不处理
		}

		// 支持返回单条 { topic=, data= } 或数组
		for _, item := range flatten(lv) {
			m := fromLuaValue(item)
			obj, ok := m.(map[string]any)
			if !ok {
				out = append(out, OutMessage{Topic: r.Topic, Payload: mustJSON(m)})
				continue
			}

			topic, _ := obj["topic"].(string)
			if topic == "" {
				topic = r.Topic
			}
			data, ok := obj["data"]
			if !ok {
				data = obj // 没写 data 就把整个返回值当报文
			}
			out = append(out, OutMessage{Topic: topic, Payload: mustJSON(data)})
		}
	}
	return out, nil
}

func (a *Adapter) matchIn(topic string) (Rule, bool) {
	for _, r := range a.in {
		if !r.Enabled {
			continue
		}
		if r.Topic == topic {
			return r, true
		}
		// 支持 + 与 # 通配（与 MQTT 一致）
		if topicMatch(r.Topic, topic) {
			return r, true
		}
	}
	return Rule{}, false
}

// topicMatch MQTT 主题通配：+ 单层，# 多层。
func topicMatch(pattern, topic string) bool {
	p := strings.Split(pattern, "/")
	t := strings.Split(topic, "/")
	for i, seg := range p {
		if seg == "#" {
			return true
		}
		if i >= len(t) {
			return false
		}
		if seg == "+" {
			continue
		}
		if seg != t[i] {
			return false
		}
	}
	return len(p) == len(t)
}

// runScript 执行一段适配脚本，返回脚本的返回值。
func runScript(script string, globals map[string]any) (lua.LValue, error) {
	L := lua.NewState()
	defer L.Close()

	if strings.TrimSpace(script) == "" {
		return nil, errors.New("脚本为空")
	}

	for k, v := range globals {
		L.SetGlobal(k, toLuaValue(L, v))
	}

	ctx, cancel := context.WithTimeout(context.Background(), ScriptTimeout)
	defer cancel()
	L.SetContext(ctx)

	if err := L.DoString(script); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("脚本执行超时")
		}
		return nil, err
	}
	return L.Get(-1), nil
}

// toLuaValue 把解码后的 JSON 结构转成 Lua 值。
func toLuaValue(L *lua.LState, v any) lua.LValue {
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
			t.RawSetInt(i+1, toLuaValue(L, item))
		}
		return t
	case map[string]any:
		t := L.NewTable()
		for k, item := range x {
			t.RawSetString(k, toLuaValue(L, item))
		}
		return t
	default:
		return lua.LString(fmt.Sprint(v))
	}
}

// fromLuaValue Lua 值转 Go 结构（便于再序列化成 JSON）。
func fromLuaValue(lv lua.LValue) any {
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
		// 数组还是对象：看是否有连续数字键
		maxN := t.MaxN()
		if maxN > 0 && maxN == t.Len() {
			arr := make([]any, 0, maxN)
			for i := 1; i <= maxN; i++ {
				arr = append(arr, fromLuaValue(t.RawGetInt(i)))
			}
			return arr
		}
		obj := map[string]any{}
		t.ForEach(func(k, v lua.LValue) {
			if k.Type() == lua.LTNumber {
				obj[k.String()] = fromLuaValue(v)
				return
			}
			obj[k.String()] = fromLuaValue(v)
		})
		return obj
	default:
		return lv.String()
	}
}

// flatten 把返回值拆成若干条（支持脚本返回数组）。
func flatten(lv lua.LValue) []lua.LValue {
	t, ok := lv.(*lua.LTable)
	if !ok {
		return []lua.LValue{lv}
	}
	if t.MaxN() > 0 && t.RawGetInt(1) != lua.LNil {
		out := make([]lua.LValue, 0, t.MaxN())
		for i := 1; i <= t.MaxN(); i++ {
			out = append(out, t.RawGetInt(i))
		}
		return out
	}
	return []lua.LValue{lv}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return b
}

// AssembleReport 用脚本组装上送报文。
//
// 与出站适配的区别：这里拿到的是**原始采集值**（模型 + 点位 + meta），
// 而不是已经过 cleaning() 压缩过的报文。后者把点位 ID 换成了序号、
// 丢掉了 meta，平台字段一旦不是那个形状就无从映射。
//
// 脚本入参：
//
//	models  []{ id, name, points[]{ id, name, des, address, value, strValue,
//	                                code, er, type, rate, meta } }
//	gid     终端编号
//	now     Unix 秒
//
// 返回值（与出站适配同构）：
//
//	{ topic = "...", data = {...} }   或它的数组；返回 nil 表示这轮不发
func AssembleReport(script string, models any, gid string) ([]OutMessage, error) {
	raw, err := json.Marshal(models)
	if err != nil {
		return nil, err
	}
	var val any
	if err := json.Unmarshal(raw, &val); err != nil {
		return nil, err
	}

	lv, err := runScript(script, map[string]any{
		"models": val,
		"gid":    gid,
		"now":    time.Now().Unix(),
	})
	if err != nil {
		return nil, fmt.Errorf("上报报文脚本出错: %w", err)
	}
	if lv == nil || lv == lua.LNil || lv == lua.LFalse {
		return nil, nil
	}

	var out []OutMessage
	for _, item := range flatten(lv) {
		m := fromLuaValue(item)
		obj, ok := m.(map[string]any)
		if !ok {
			out = append(out, OutMessage{Payload: mustJSON(m)})
			continue
		}
		topic, _ := obj["topic"].(string)
		data, ok := obj["data"]
		if !ok {
			data = obj
		}
		out = append(out, OutMessage{Topic: topic, Payload: mustJSON(data)})
	}
	return out, nil
}

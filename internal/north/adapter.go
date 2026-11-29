package north

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"trcb/internal/seam"
	"trcb/model"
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

	v, err := seam.Run(rule.Script, map[string]any{
		"topic": topic,
		"msg":   msg,
		"raw":   string(payload),
	})
	if err != nil {
		return nil, false, fmt.Errorf("入站适配脚本出错: %w", err)
	}

	// nil：脚本明确表示不处理
	if v == nil {
		return nil, false, errors.New("适配脚本丢弃了这条消息")
	}

	raw, err := json.Marshal(seam.NormalizeTask(v))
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

	var outMsgs []OutMessage
	for _, r := range a.out {
		if !r.Enabled {
			continue
		}

		out, err := seam.RunOut(r.Script, map[string]any{
			"kind": kind,
			"msg":  msg,
			"raw":  string(standard),
		})
		if err != nil {
			return nil, fmt.Errorf("出站适配脚本出错: %w", err)
		}
		for _, m := range out {
			outMsgs = append(outMsgs, OutMessage{Topic: m.Topic, Payload: m.Payload})
		}
	}
	return outMsgs, nil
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

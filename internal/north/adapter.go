package north

import (
	"fmt"

	"trcb/internal/seam"
)

// 方向。
const (
	DirIn  = "in"
	DirOut = "out"
)

// Rule 一条出站主题规则。
type Rule struct {
	// Topic 目标主题；为空表示沿用默认上报主题
	Topic string
	// Script 把标准报文转成平台报文的 Lua
	Script string
	// Enabled 是否启用
	Enabled bool
}

// OutAdapter 出站报文适配：标准报文 --脚本--> 平台报文（可多条、可改主题）。
//
// 入站方向（平台报文 -> 标准任务）在 internal/app/ingress，
// 这里只保留"发出去之前怎么改"。
type OutAdapter struct {
	rules []Rule
}

// NewOutAdapter 由规则构建。
func NewOutAdapter(rules []Rule) *OutAdapter { return &OutAdapter{rules: rules} }

// OutMessage 一条出站消息。
type OutMessage struct {
	Topic   string
	Payload []byte
}

// Outbound 把标准报文转成平台格式。
//
// kind: "report"（采集上报）或 "notice"（分支通知）。
// 返回为空表示没有匹配规则，由调用方回退到默认主题。
func (a *OutAdapter) Outbound(kind string, standard []byte) ([]OutMessage, error) {
	if a == nil || len(a.rules) == 0 {
		return nil, nil
	}

	msg := seam.Decode(standard)

	var out []OutMessage
	for _, r := range a.rules {
		if !r.Enabled {
			continue
		}

		msgs, err := seam.RunOut(r.Script, map[string]any{
			"kind": kind,
			"msg":  msg,
			"raw":  string(standard),
		})
		if err != nil {
			return nil, fmt.Errorf("出站适配脚本出错: %w", err)
		}
		for _, m := range msgs {
			topic := m.Topic
			if topic == "" {
				topic = r.Topic
			}
			out = append(out, OutMessage{Topic: topic, Payload: m.Payload})
		}
	}
	return out, nil
}

package uplink

import (
	"fmt"

	"trcb/internal/domain"
	"trcb/internal/seam"
)

// OutRule 一条出站规则：把标准报文转成平台格式。
type OutRule struct {
	// Topic 目标主题；为空表示沿用默认上报主题
	Topic string
	// Script 转换脚本
	Script string
	// Enabled 是否启用
	Enabled bool
}

// OutRules 出站规则集，实现 north.Transformer。
//
// 与上行组装的分工：
//
//	assemble  从原始采集值组装出**标准报文**（平台无关）
//	OutRules  把标准报文改写成**平台报文**（可拆多条、可改主题）
type OutRules struct {
	rules []OutRule
}

// NewOutRules 由规则构建。
func NewOutRules(rules []OutRule) *OutRules { return &OutRules{rules: rules} }

// Empty 没有配置任何出站规则。
func (o *OutRules) Empty() bool { return o == nil || len(o.rules) == 0 }

// Apply 把标准报文转成平台格式。
//
// kind: "report"（采集上报）或 "notice"（分支通知）。
// 返回为空表示不作转换，由调用方回退到默认主题。
func (o *OutRules) Apply(kind string, standard []byte) ([]domain.OutMessage, error) {
	if o.Empty() {
		return nil, nil
	}

	msg := seam.Decode(standard)

	var out []domain.OutMessage
	for _, r := range o.rules {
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
			out = append(out, domain.OutMessage{Topic: topic, Payload: m.Payload})
		}
	}
	return out, nil
}

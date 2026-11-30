// Package ingress 是控制接入层：把平台下发的报文变成标准任务。
//
//	平台报文（任意格式） --Lua--> 标准任务（model.MainBranch）
//
// 与 uplink（上行）对称：上行把标准数据变成平台报文，这里反过来。
// 传输层（MQTT/HTTP）把原始字节交给它，它只关心"怎么理解这份报文"，
// 不关心字节是从哪条链路来的。
package ingress

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"trcb/internal/seam"
	"trcb/model"
)

// Rule 一条入站规则。
type Rule struct {
	// Topic 订阅主题，支持 MQTT 通配（+ 单层、# 多层）
	Topic string
	// Script 把平台报文转成标准任务的 Lua
	Script string
	// Enabled 是否启用
	Enabled bool
}

// InboundTimeout 入站脚本的默认预算。
//
// 入站可能要 runJobWait 等一段控制流程跑完（几秒级），
// 用转换脚本那 300ms 会把它提前掐死。
const InboundTimeout = 60 * time.Second

// Ingress 入站适配器。
//
// rules 为空时退化为"报文本身就是标准任务"（旧行为），
// 这样没配规则的老现场不受影响。
type Ingress struct {
	rules []Rule
	// gid 终端编号。脚本里用 gid 取，握手时正好回给平台。
	gid string
	// Timeout 单条报文的处理预算。入站可能等任务跑完，比转换脚本宽。
	Timeout time.Duration
	// env 这次通道的发送目标与会话（多通道时按通道绑定）
	env seam.Env
}

// New 由规则构建。
func New(rules []Rule) *Ingress { return &Ingress{rules: rules} }

// NewWithGid 由规则构建，并带上终端编号供脚本使用。
func NewWithGid(rules []Rule, gid string) *Ingress {
	return &Ingress{rules: rules, gid: gid, Timeout: InboundTimeout}
}

// SetEnv 绑定这条通道的发送目标与会话。
func (i *Ingress) SetEnv(env seam.Env) { i.env = env }

// Topics 需要订阅的全部主题。
func (i *Ingress) Topics() []string {
	if i == nil {
		return nil
	}
	out := make([]string, 0, len(i.rules))
	for _, r := range i.rules {
		if r.Enabled && strings.TrimSpace(r.Topic) != "" {
			out = append(out, r.Topic)
		}
	}
	return out
}

// Accept 把一条平台报文转成标准任务。
//
// 返回 ok=false 表示这条消息不该被处理（无匹配规则、脚本丢弃）。
func (i *Ingress) Accept(topic string, payload []byte) (*model.MainBranch, bool, error) {
	if i == nil || len(i.rules) == 0 {
		// 没有配置入站规则：按标准报文直接解析（旧行为）
		var mb model.MainBranch
		if err := json.Unmarshal(payload, &mb); err != nil {
			return nil, false, err
		}
		return &mb, true, nil
	}

	rule, ok := i.match(topic)
	if !ok {
		return nil, false, fmt.Errorf("没有匹配 %q 的入站规则", topic)
	}

	v, err := seam.RunIn(rule.Script, map[string]any{
		"topic": topic,
		"msg":   seam.Decode(payload),
		"raw":   string(payload),
		"gid":   i.gid,
	}, i.timeout(), i.env)
	if err != nil {
		return nil, false, fmt.Errorf("入站适配脚本出错: %w", err)
	}
	if v == nil {
		// 脚本返回 nil：明确表示不处理这条消息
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

func (i *Ingress) match(topic string) (Rule, bool) {
	for _, r := range i.rules {
		if !r.Enabled {
			continue
		}
		if r.Topic == topic || Match(r.Topic, topic) {
			return r, true
		}
	}
	return Rule{}, false
}

// Match MQTT 主题通配：+ 单层，# 多层。
func Match(pattern, topic string) bool {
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

// timeout 当前预算，未设置时用默认值。
func (i *Ingress) timeout() time.Duration {
	if i.Timeout > 0 {
		return i.Timeout
	}
	return InboundTimeout
}

package north

import (
	"encoding/json"
	"testing"
)

// TestOutboundRewrites 标准报文 → 平台格式，并可改主题。
func TestOutboundRewrites(t *testing.T) {
	a := NewOutAdapter([]Rule{{
		Topic: "", Enabled: true,
		Script: `
return {
  topic = "platform/ABC/report",
  data = { orderNo = msg.Seq, ts = 1700000000, payload = msg.Branch },
}`,
	}})

	standard := []byte(`{"Seq":"ORD-9","Branch":[{"Index":0}]}`)
	msgs, err := a.Outbound("report", standard)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("应产出 1 条，实际 %d", len(msgs))
	}
	if msgs[0].Topic != "platform/ABC/report" {
		t.Fatalf("Topic = %q", msgs[0].Topic)
	}

	var got map[string]any
	if err := json.Unmarshal(msgs[0].Payload, &got); err != nil {
		t.Fatalf("产出不是 JSON: %v", err)
	}
	if got["orderNo"] != "ORD-9" {
		t.Fatalf("orderNo = %v", got["orderNo"])
	}
}

// TestOutboundMultiple 一条规则可产出多条消息。
func TestOutboundMultiple(t *testing.T) {
	a := NewOutAdapter([]Rule{{
		Topic: "", Enabled: true,
		Script: `
return {
  { topic = "t/a", data = { n = 1 } },
  { topic = "t/b", data = { n = 2 } },
}`,
	}})

	msgs, err := a.Outbound("report", []byte(`{"Seq":"x"}`))
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("应产出 2 条，实际 %d", len(msgs))
	}
	if msgs[0].Topic != "t/a" || msgs[1].Topic != "t/b" {
		t.Fatalf("主题不对: %q %q", msgs[0].Topic, msgs[1].Topic)
	}
}

// TestOutboundRuleTopicFallback 脚本没给主题时用规则里的主题。
func TestOutboundRuleTopicFallback(t *testing.T) {
	a := NewOutAdapter([]Rule{{
		Topic: "rule/topic", Enabled: true,
		Script: `return { data = { a = 1 } }`,
	}})

	msgs, err := a.Outbound("report", []byte(`{}`))
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Topic != "rule/topic" {
		t.Fatalf("应回退到规则主题: %+v", msgs)
	}
}

// TestOutboundNoRulesPassThrough 没配出站规则时返回空，由调用方走默认主题。
func TestOutboundNoRulesPassThrough(t *testing.T) {
	a := NewOutAdapter(nil)
	msgs, err := a.Outbound("report", []byte(`{}`))
	if err != nil || len(msgs) != 0 {
		t.Fatalf("应返回空, msgs=%d err=%v", len(msgs), err)
	}
}

// TestOutboundNilScriptDoesNotPanic 禁用规则不执行。
func TestOutboundDisabled(t *testing.T) {
	a := NewOutAdapter([]Rule{{Topic: "t", Enabled: false, Script: `return { data = {} }`}})
	msgs, err := a.Outbound("report", []byte(`{}`))
	if err != nil || len(msgs) != 0 {
		t.Fatalf("禁用的规则不应产出: msgs=%d err=%v", len(msgs), err)
	}
}

// TestOutboundScriptError 脚本报错要带出来，不能静默吞掉。
func TestOutboundScriptError(t *testing.T) {
	a := NewOutAdapter([]Rule{{Topic: "", Enabled: true, Script: `this is not lua`}})
	if _, err := a.Outbound("report", []byte(`{}`)); err == nil {
		t.Fatal("语法错误应报错")
	}
}

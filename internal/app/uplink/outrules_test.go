package uplink

import (
	"encoding/json"
	"testing"
)

// TestOutRulesRewrite 标准报文 → 平台格式，并可改主题。
func TestOutRulesRewrite(t *testing.T) {
	o := NewOutRules([]OutRule{{
		Enabled: true,
		Script: `
return {
  topic = "platform/ABC/report",
  data = { orderNo = msg.Seq, payload = msg.Branch },
}`,
	}})

	msgs, err := o.Apply("report", []byte(`{"Seq":"ORD-9","Branch":[{"Index":0}]}`))
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Topic != "platform/ABC/report" {
		t.Fatalf("应产出带主题的一条: %+v", msgs)
	}

	var got map[string]any
	if err := json.Unmarshal(msgs[0].Payload, &got); err != nil {
		t.Fatalf("产出不是 JSON: %v", err)
	}
	if got["orderNo"] != "ORD-9" {
		t.Fatalf("orderNo = %v", got["orderNo"])
	}
}

// TestOutRulesMultiple 一条规则可产出多条消息。
func TestOutRulesMultiple(t *testing.T) {
	o := NewOutRules([]OutRule{{Enabled: true, Script: `
return {
  { topic = "t/a", data = { n = 1 } },
  { topic = "t/b", data = { n = 2 } },
}`}})

	msgs, err := o.Apply("report", []byte(`{"Seq":"x"}`))
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Topic != "t/a" || msgs[1].Topic != "t/b" {
		t.Fatalf("应产出两条不同主题: %+v", msgs)
	}
}

// TestOutRulesTopicFallback 脚本没给主题时用规则里的主题。
func TestOutRulesTopicFallback(t *testing.T) {
	o := NewOutRules([]OutRule{{Topic: "rule/topic", Enabled: true, Script: `return { data = { a = 1 } }`}})
	msgs, err := o.Apply("report", []byte(`{}`))
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Topic != "rule/topic" {
		t.Fatalf("应回退到规则主题: %+v", msgs)
	}
}

// TestOutRulesEmpty 没配规则时返回空，由调用方走默认主题。
func TestOutRulesEmpty(t *testing.T) {
	for _, o := range []*OutRules{nil, NewOutRules(nil)} {
		msgs, err := o.Apply("report", []byte(`{}`))
		if err != nil || len(msgs) != 0 {
			t.Fatalf("应返回空: msgs=%d err=%v", len(msgs), err)
		}
	}
}

// TestOutRulesDisabled 禁用的规则不执行。
func TestOutRulesDisabled(t *testing.T) {
	o := NewOutRules([]OutRule{{Topic: "t", Enabled: false, Script: `return { data = {} }`}})
	msgs, err := o.Apply("report", []byte(`{}`))
	if err != nil || len(msgs) != 0 {
		t.Fatalf("禁用规则不应产出: msgs=%d err=%v", len(msgs), err)
	}
}

// TestOutRulesScriptError 脚本报错要带出来。
func TestOutRulesScriptError(t *testing.T) {
	o := NewOutRules([]OutRule{{Enabled: true, Script: `this is not lua`}})
	if _, err := o.Apply("report", []byte(`{}`)); err == nil {
		t.Fatal("语法错误应报错")
	}
}

// TestOutRulesNoticeKind kind 要透传给脚本（区分上报与通知）。
func TestOutRulesNoticeKind(t *testing.T) {
	o := NewOutRules([]OutRule{{Enabled: true, Script: `return { data = { k = kind } }`}})
	msgs, err := o.Apply("notice", []byte(`{}`))
	if err != nil || len(msgs) != 1 {
		t.Fatalf("失败: %+v %v", msgs, err)
	}
	var got map[string]any
	_ = json.Unmarshal(msgs[0].Payload, &got)
	if got["k"] != "notice" {
		t.Fatalf("kind = %v", got["k"])
	}
}

package ingress

import (
	"strings"
	"testing"
)

// TestAcceptMapsCustomFormat 平台自定义报文 → 标准任务。
func TestAcceptMapsCustomFormat(t *testing.T) {
	ing := New([]Rule{{
		Topic:   "platform/+/cmd",
		Enabled: true,
		Script: `
if msg.action ~= "close" then
  return nil
end
return {
  Seq = msg.orderNo,
  Opt = 1,
  Params = '{"cabinet":"' .. tostring(msg.cabinet) .. '"}',
  Branch = {},
}`,
	}})

	payload := []byte(`{"orderNo":"ORD-1","action":"close","cabinet":3}`)
	mb, ok, err := ing.Accept("platform/ABC/cmd", payload)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if !ok {
		t.Fatal("应被处理")
	}
	if mb.Seq != "ORD-1" || mb.Opt != 1 {
		t.Fatalf("Seq=%q Opt=%d", mb.Seq, mb.Opt)
	}
	if !strings.Contains(mb.Params, `"cabinet":"3"`) {
		t.Fatalf("Params = %q", mb.Params)
	}
}

// TestAcceptScriptDrops 脚本返回 nil 表示不处理这条消息。
func TestAcceptScriptDrops(t *testing.T) {
	ing := New([]Rule{{Topic: "t", Enabled: true, Script: `return nil`}})
	if _, ok, err := ing.Accept("t", []byte(`{}`)); ok || err == nil {
		t.Fatalf("应被丢弃并给出原因, ok=%v err=%v", ok, err)
	}
}

// TestAcceptNoMatch 主题不匹配要报错，而不是当成标准报文硬解。
func TestAcceptNoMatch(t *testing.T) {
	ing := New([]Rule{{Topic: "a/b", Enabled: true, Script: "return msg"}})
	if _, ok, err := ing.Accept("other", []byte(`{}`)); ok || err == nil {
		t.Fatal("未匹配主题应失败")
	}
}

// TestAcceptFallbackWithoutRules 没配规则时保持旧行为（直接按标准报文解析）。
func TestAcceptFallbackWithoutRules(t *testing.T) {
	ing := New(nil)
	mb, ok, err := ing.Accept("any", []byte(`{"Seq":"S1","Opt":0}`))
	if err != nil || !ok || mb.Seq != "S1" {
		t.Fatalf("回退解析失败: ok=%v err=%v", ok, err)
	}
}

// TestAcceptEmptyBranchTable Lua 的 Branch = {} 要能归一成空数组。
func TestAcceptEmptyBranchTable(t *testing.T) {
	ing := New([]Rule{{Topic: "t", Enabled: true, Script: `return { Seq = "x", Branch = {} }`}})
	mb, ok, err := ing.Accept("t", []byte(`{}`))
	if err != nil || !ok {
		t.Fatalf("应成功: ok=%v err=%v", ok, err)
	}
	if len(mb.Branch) != 0 {
		t.Fatalf("Branch 应为空: %+v", mb.Branch)
	}
}

// TestAcceptResultNotTask 脚本产出不是任务时应报错，而不是给出半个对象。
func TestAcceptResultNotTask(t *testing.T) {
	ing := New([]Rule{{Topic: "t", Enabled: true, Script: `return { nope = 1, Seq = 123 }`}})
	if _, _, err := ing.Accept("t", []byte(`{}`)); err == nil {
		t.Fatal("Seq 类型不对时应报错")
	}
}

// TestTopics 只返回启用的主题。
func TestTopics(t *testing.T) {
	ing := New([]Rule{
		{Topic: "a", Enabled: true},
		{Topic: "b", Enabled: false},
		{Topic: "", Enabled: true},
	})
	got := ing.Topics()
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("Topics = %v", got)
	}
}

// TestMatch MQTT 通配符语义。
func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, topic string
		want           bool
	}{
		{"a/b", "a/b", true},
		{"a/+", "a/b", true},
		{"a/+", "a/b/c", false},
		{"a/#", "a/b/c", true},
		{"a/#", "a", true},
		{"#", "anything/here", true},
		{"a/b", "a/c", false},
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.topic); got != c.want {
			t.Fatalf("%q 匹配 %q = %v, 期望 %v", c.pattern, c.topic, got, c.want)
		}
	}
}

// TestAcceptProvidesGid 脚本里能拿到终端编号，握手时直接回给平台。
func TestAcceptProvidesGid(t *testing.T) {
	ing := NewWithGid([]Rule{{
		Topic: "t", Enabled: true,
		Script: `return { Seq = gid, Opt = 0, Branch = {} }`,
	}}, "SBUS-01")

	mb, ok, err := ing.Accept("t", []byte(`{}`))
	if err != nil || !ok {
		t.Fatalf("失败: ok=%v err=%v", ok, err)
	}
	if mb.Seq != "SBUS-01" {
		t.Fatalf("gid 没传进脚本: Seq=%q", mb.Seq)
	}
}

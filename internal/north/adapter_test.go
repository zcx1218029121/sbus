package north

import (
	"encoding/json"
	"strings"
	"testing"

	"trcb/model"
)

// TestInboundMapsCustomFormat 平台自定义报文 → 标准任务。
func TestInboundMapsCustomFormat(t *testing.T) {
	a := NewAdapter([]Rule{{
		Topic:   "platform/+/cmd",
		Enabled: true,
		Script: `
-- 平台报文：{ orderNo, action, cabinet }
if msg.action ~= "close" then
  return nil
end
return {
  Seq = msg.orderNo,
  Opt = 1,
  Params = '{"cabinet":"' .. tostring(msg.cabinet) .. '"}',
  Branch = {},
}`,
	}}, nil)

	payload := []byte(`{"orderNo":"ORD-1","action":"close","cabinet":3}`)
	mb, ok, err := a.Inbound("platform/ABC/cmd", payload)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	if !ok {
		t.Fatal("应被处理")
	}
	if mb.Seq != "ORD-1" {
		t.Fatalf("Seq = %q", mb.Seq)
	}
	if mb.Opt != 1 {
		t.Fatalf("Opt = %d，期望 1", mb.Opt)
	}
	if !strings.Contains(mb.Params, `"cabinet":"3"`) {
		t.Fatalf("Params = %q", mb.Params)
	}
}

// TestInboundScriptDrops 脚本返回 nil 表示不处理这条消息。
func TestInboundScriptDrops(t *testing.T) {
	a := NewAdapter([]Rule{{
		Topic: "t", Enabled: true,
		Script: `return nil`,
	}}, nil)

	if _, ok, err := a.Inbound("t", []byte(`{}`)); ok || err == nil {
		t.Fatalf("应被丢弃并给出原因, ok=%v err=%v", ok, err)
	}
}

// TestInboundNoMatch 主题不匹配要报错，而不是当成标准报文硬解。
func TestInboundNoMatch(t *testing.T) {
	a := NewAdapter([]Rule{{Topic: "a/b", Enabled: true, Script: "return msg"}}, nil)
	if _, ok, err := a.Inbound("other", []byte(`{}`)); ok || err == nil {
		t.Fatal("未匹配主题应失败")
	}
}

// TestInboundFallbackWithoutRules 没配规则时保持旧行为（直接按标准报文解析）。
func TestInboundFallbackWithoutRules(t *testing.T) {
	a := NewAdapter(nil, nil)
	mb, ok, err := a.Inbound("any", []byte(`{"Seq":"S1","Opt":0}`))
	if err != nil || !ok || mb.Seq != "S1" {
		t.Fatalf("回退解析失败: ok=%v err=%v", ok, err)
	}
}

// TestOutboundRewrites 标准报文 → 平台格式，并可改主题。
func TestOutboundRewrites(t *testing.T) {
	a := NewAdapter(nil, []Rule{{
		Topic: "", Enabled: true,
		Script: `
return {
  topic = "platform/ABC/report",
  data = {
    orderNo = msg.Seq,
    ts = 1700000000,
    payload = msg.Branch,
  },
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
	a := NewAdapter(nil, []Rule{{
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

// TestOutboundNoRulesPassThrough 没配出站规则时返回空，由调用方走默认主题。
func TestOutboundNoRulesPassThrough(t *testing.T) {
	a := NewAdapter(nil, nil)
	msgs, err := a.Outbound("report", []byte(`{}`))
	if err != nil || len(msgs) != 0 {
		t.Fatalf("应返回空, msgs=%d err=%v", len(msgs), err)
	}
}

// TestScriptErrorIsReported 脚本报错要带出来，不能静默吞掉。
func TestScriptErrorIsReported(t *testing.T) {
	a := NewAdapter([]Rule{{Topic: "t", Enabled: true, Script: `this is not lua`}}, nil)
	if _, _, err := a.Inbound("t", []byte(`{}`)); err == nil {
		t.Fatal("语法错误应报错")
	}
}

// TestScriptTimeout 死循环要被超时打断。
func TestScriptTimeout(t *testing.T) {
	a := NewAdapter([]Rule{{Topic: "t", Enabled: true, Script: `while true do end`}}, nil)
	if _, _, err := a.Inbound("t", []byte(`{}`)); err == nil {
		t.Fatal("死循环应超时失败")
	}
}

// TestTopicMatch MQTT 通配符语义。
func TestTopicMatch(t *testing.T) {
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
		if got := topicMatch(c.pattern, c.topic); got != c.want {
			t.Fatalf("%q 匹配 %q = %v, 期望 %v", c.pattern, c.topic, got, c.want)
		}
	}
}

var _ = model.MainBranch{}

// ---- 上报报文组装 ----

type testPoint struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Value    float64           `json:"value"`
	StrValue string            `json:"strValue"`
	Meta     map[string]string `json:"meta"`
}

type testModel struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Points []testPoint `json:"points"`
}

// TestAssembleReportSeesRawData 脚本能拿到真实点位 ID 与 meta。
//
// 内置报文把点位 ID 压成序号、丢掉 meta，平台字段一变就没法映射；
// 这里验证脚本路径拿到的确实原始数据。
func TestAssembleReportSeesRawData(t *testing.T) {
	models := []testModel{{
		ID:   "battery",
		Name: "电池组1",
		Points: []testPoint{
			{ID: "voltage", Name: "电压", Value: 220.5, Meta: map[string]string{"type": "battery", "g": "单仓"}},
		},
	}}

	script := `
local m = models[1]
local p = m.points[1]
return {
  topic = "platform/report",
  data = {
    dev = m.id,
    code = p.id,                          -- 真实点位 ID
    v = p.value,
    grp = p.meta and p.meta.g or "",      -- meta 可用
  },
}`

	msgs, err := AssembleReport(script, models, "20000001")
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("应产出 1 条，实际 %d", len(msgs))
	}
	if msgs[0].Topic != "platform/report" {
		t.Fatalf("topic = %q", msgs[0].Topic)
	}

	var got map[string]any
	if err := json.Unmarshal(msgs[0].Payload, &got); err != nil {
		t.Fatalf("产出不是 JSON: %v", err)
	}
	if got["code"] != "voltage" {
		t.Fatalf("code = %v，期望真实点位 ID", got["code"])
	}
	if got["grp"] != "单仓" {
		t.Fatalf("meta 未透传: %v", got["grp"])
	}
	if got["v"].(float64) != 220.5 {
		t.Fatalf("值 = %v", got["v"])
	}
}

// TestAssembleReportMultiple 一次可产出多条（比如按主题拆分）。
func TestAssembleReportMultiple(t *testing.T) {
	models := []testModel{{ID: "m1", Points: []testPoint{{ID: "p1", Value: 1}}}}
	script := `
return {
  { topic = "t/a", data = { v = models[1].points[1].value } },
  { topic = "t/b", data = { id = models[1].id } },
}`
	msgs, err := AssembleReport(script, models, "g")
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Topic != "t/a" || msgs[1].Topic != "t/b" {
		t.Fatalf("应产出两条不同主题: %+v", msgs)
	}
}

// TestAssembleReportNilSkips 返回 nil 表示这轮不发。
func TestAssembleReportNilSkips(t *testing.T) {
	msgs, err := AssembleReport(`return nil`, []testModel{}, "g")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("应不产出，实际 %d", len(msgs))
	}
}

// TestAssembleReportNoTopic 不返回 topic 时由调用方用默认主题。
func TestAssembleReportNoTopic(t *testing.T) {
	msgs, err := AssembleReport(`return { data = { a = 1 } }`, []testModel{}, "g")
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Topic != "" {
		t.Fatalf("topic 应为空: %+v", msgs)
	}
}

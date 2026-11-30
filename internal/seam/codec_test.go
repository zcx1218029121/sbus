package seam

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

// ---- 拆包 / 封包 ----

// TestLineFramer 行分帧：一行一帧，忽略空行，封包补换行。
func TestLineFramer(t *testing.T) {
	f := LineFramer{}
	r := bufio.NewReader(strings.NewReader("{\"a\":1}\n\n{\"b\":2}\n"))

	for _, want := range []string{`{"a":1}`, `{"b":2}`} {
		got, err := f.ReadFrame(r)
		if err != nil {
			t.Fatalf("拆包失败: %v", err)
		}
		if string(got) != want {
			t.Fatalf("拆出 %q，期望 %q", got, want)
		}
	}

	enc, err := f.WriteFrame([]byte(`{"a":1}`))
	if err != nil || string(enc) != "{\"a\":1}\n" {
		t.Fatalf("封包结果 %q err=%v", enc, err)
	}
}

// TestLen4Framer 长度前缀分帧：往返一致。
func TestLen4Framer(t *testing.T) {
	f := Len4Framer{}
	frame := []byte(`{"grid":"frame-1"}`)

	wire, err := f.WriteFrame(frame)
	if err != nil {
		t.Fatalf("封包失败: %v", err)
	}
	if len(wire) != 4+len(frame) {
		t.Fatalf("帧长 %d", len(wire))
	}

	got, err := f.ReadFrame(bufio.NewReader(bytes.NewReader(wire)))
	if err != nil {
		t.Fatalf("拆包失败: %v", err)
	}
	if !bytes.Equal(got, frame) {
		t.Fatalf("往返不一致: %q", got)
	}
}

// TestLen4FramerRejectsHuge 超大长度要拒绝，避免按对端给的数字分配内存。
func TestLen4FramerRejectsHuge(t *testing.T) {
	f := Len4Framer{}
	hdr := []byte{0x7F, 0xFF, 0xFF, 0xFF} // 约 2GB
	if _, err := f.ReadFrame(bufio.NewReader(bytes.NewReader(hdr))); err == nil {
		t.Fatal("超大长度应被拒绝")
	}
}

// ---- 解析协议 ----

// TestRawCodecPassThrough 内置协议不解析字段：帧就是报文。
func TestRawCodecPassThrough(t *testing.T) {
	c, err := CodecByName("line")
	if err != nil {
		t.Fatalf("取 codec 失败: %v", err)
	}

	kind, payload, err := c.Parse([]byte(`{"a":1}`))
	if err != nil || kind != "" || string(payload) != `{"a":1}` {
		t.Fatalf("Parse = %q %q %v", kind, payload, err)
	}

	frame, err := c.Build("", []byte(`{"a":1}`))
	if err != nil || string(frame) != `{"a":1}` {
		t.Fatalf("Build = %q %v", frame, err)
	}

	if _, ok := c.(FramedCodec); !ok {
		t.Fatal("内置协议应自带拆包器")
	}
}

// tlvCodec 自定义协议：帧内容 = kind 字节 + 正文，用行分帧。
//
// 证明"分帧"与"报文解析"是两件事：这里沿用行分帧，只换了解析。
type tlvCodec struct{}

func (tlvCodec) Name() string { return "tlv" }

func (tlvCodec) Parse(frame []byte) (string, []byte, error) {
	if len(frame) < 1 {
		return "", nil, errors.New("帧太短")
	}
	return string(frame[0]), frame[1:], nil
}

func (tlvCodec) Build(kind string, payload []byte) ([]byte, error) {
	k := byte('0')
	if kind != "" {
		k = kind[0]
	}
	out := make([]byte, 0, len(payload)+1)
	out = append(out, k)
	return append(out, payload...), nil
}

// stxCodec 自带拆包：STX + 帧类型 + 正文 + ETX。
type stxCodec struct{}

func (stxCodec) Name() string { return "stx" }

func (stxCodec) Parse(frame []byte) (string, []byte, error) {
	if len(frame) < 1 {
		return "", nil, errors.New("帧太短")
	}
	return string(frame[0]), frame[1:], nil
}

func (stxCodec) Build(kind string, payload []byte) ([]byte, error) {
	k := byte('0')
	if kind != "" {
		k = kind[0]
	}
	out := make([]byte, 0, len(payload)+1)
	out = append(out, k)
	return append(out, payload...), nil
}

func (stxCodec) Framer() Framer { return stxFramer{} }

// stxFramer STX(0x02) + 正文 + ETX(0x03)。
type stxFramer struct{}

func (stxFramer) ReadFrame(r *bufio.Reader) ([]byte, error) {
	b, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	if b != 0x02 {
		return nil, errors.New("帧起始字节不是 STX")
	}
	var out []byte
	for {
		b, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		if b == 0x03 {
			return out, nil
		}
		out = append(out, b)
	}
}

func (stxFramer) WriteFrame(frame []byte) ([]byte, error) {
	out := make([]byte, 0, len(frame)+2)
	out = append(out, 0x02)
	out = append(out, frame...)
	return append(out, 0x03), nil
}

// TestCodecComposition 同一套解析可配不同分帧，反之亦然。
func TestCodecComposition(t *testing.T) {
	// 1) 自定义解析 + 默认行分帧
	if f := FramerOf(tlvCodec{}); f != nil {
		if _, ok := f.(LineFramer); !ok {
			t.Fatalf("未自带分帧时应退回行分帧，实际 %T", f)
		}
	}

	// 2) 自带分帧的协议用自己的
	f := FramerOf(stxCodec{})
	if _, ok := f.(stxFramer); !ok {
		t.Fatalf("自带分帧应被采用，实际 %T", f)
	}

	wire, _ := f.WriteFrame([]byte("T{\"x\":1}"))
	if wire[0] != 0x02 || wire[len(wire)-1] != 0x03 {
		t.Fatalf("帧不对: % x", wire)
	}

	frame, err := f.ReadFrame(bufio.NewReader(bytes.NewReader(wire)))
	if err != nil {
		t.Fatalf("拆包失败: %v", err)
	}
	kind, payload, err := stxCodec{}.Parse(frame)
	if err != nil || kind != "T" || string(payload) != `{"x":1}` {
		t.Fatalf("解析 = %q %q %v", kind, payload, err)
	}
}

// TestCodecByNameUnknown 未知协议要给出可用列表。
func TestCodecByNameUnknown(t *testing.T) {
	_, err := CodecByName("nope")
	if err == nil {
		t.Fatal("未知协议应报错")
	}
	if !strings.Contains(err.Error(), "line") {
		t.Fatalf("错误信息应列出可用协议: %v", err)
	}
}

// TestScriptCallsJob 接缝脚本可以按名字触发任务，入参是对象。
//
// 有了它，协议帧（遥调/遥测）就能触发一段可编排的控制流程，
// 而不是把控制逻辑写死在协议适配脚本里。
func TestScriptCallsJob(t *testing.T) {
	type call struct {
		name   string
		params map[string]any
	}
	var calls []call

	SetJobRunner(func(name string, params map[string]any) (string, error) {
		calls = append(calls, call{name, params})
		return "seq-1", nil
	})
	t.Cleanup(func() { SetJobRunner(nil) })

	out, err := Run(`
local seq = runJob("夜间巡检", { cabinet = 3, mode = "auto" })
return { seq = seq }`, nil)
	if err != nil {
		t.Fatalf("脚本执行失败: %v", err)
	}

	if len(calls) != 1 {
		t.Fatalf("应触发 1 次，实际 %d", len(calls))
	}
	if calls[0].name != "夜间巡检" {
		t.Fatalf("任务名 = %q", calls[0].name)
	}
	if calls[0].params["cabinet"] != 3.0 || calls[0].params["mode"] != "auto" {
		t.Fatalf("对象入参不对: %v", calls[0].params)
	}

	m, _ := out.(map[string]any)
	if m["seq"] != "seq-1" {
		t.Fatalf("应把执行标识回给脚本: %v", out)
	}
}

// TestScriptJobErrorIsReported 触发失败要把原因交给脚本。
func TestScriptJobErrorIsReported(t *testing.T) {
	SetJobRunner(func(string, map[string]any) (string, error) {
		return "", errors.New("没有名为 \"x\" 的任务")
	})
	t.Cleanup(func() { SetJobRunner(nil) })

	out, err := Run(`
local seq, err = runJob("x")
if err ~= nil then
  return { ok = false, err = err }
end
return { ok = true }`, nil)
	if err != nil {
		t.Fatalf("脚本不该失败: %v", err)
	}

	m, _ := out.(map[string]any)
	if m["ok"] != false {
		t.Fatalf("应把错误交给脚本: %v", m)
	}
}

// TestScriptWithoutJobRunner 没装钩子时 runJob 不存在，脚本按 nil 处理。
func TestScriptWithoutJobRunner(t *testing.T) {
	SetJobRunner(nil)

	out, err := Run(`return { has = (runJob ~= nil) }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["has"] != false {
		t.Fatalf("未安装钩子时不应暴露 runJob: %v", m)
	}
}

// TestScriptRunJobWait 接缝脚本可以触发任务并等结果（请求/应答型入站）。
func TestScriptRunJobWait(t *testing.T) {
	type call struct {
		name    string
		params  map[string]any
		timeout time.Duration
	}
	var got call

	SetJobWaiter(func(name string, params map[string]any, timeout time.Duration) (map[string]any, error) {
		got = call{name, params, timeout}
		return map[string]any{"seq": "seq-9", "done": true, "code": float64(0)}, nil
	})
	t.Cleanup(func() { SetJobWaiter(nil) })

	out, err := Run(`
local r = runJobWait("开门", { cabinet = 2 }, 8000)
if r == nil then return nil end
return { seq = r.seq, code = r.code, done = r.done }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}

	if got.name != "开门" {
		t.Fatalf("任务名 = %q", got.name)
	}
	if got.params["cabinet"] != 2.0 {
		t.Fatalf("对象入参不对: %v", got.params)
	}
	if got.timeout != 8*time.Second {
		t.Fatalf("超时 = %s，期望 8s", got.timeout)
	}

	m, _ := out.(map[string]any)
	if m["seq"] != "seq-9" || m["code"] != 0.0 || m["done"] != true {
		t.Fatalf("结果不对: %v", m)
	}
}

// TestScriptRunJobWaitCallback 第四个参数是回调，先回调再返回。
func TestScriptRunJobWaitCallback(t *testing.T) {
	SetJobWaiter(func(string, map[string]any, time.Duration) (map[string]any, error) {
		return map[string]any{"seq": "s", "done": true, "code": float64(7)}, nil
	})
	t.Cleanup(func() { SetJobWaiter(nil) })

	out, err := Run(`
local seen = nil
local r = runJobWait("x", {}, 1000, function(res) seen = res.code end)
return { code = r.code, seen = seen }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["seen"] != 7.0 {
		t.Fatalf("回调没收到结果: %v", m)
	}
}

// TestScriptRunJobWaitTimeout 等待超时要把错误交给脚本处理。
func TestScriptRunJobWaitTimeout(t *testing.T) {
	SetJobWaiter(func(string, map[string]any, time.Duration) (map[string]any, error) {
		return nil, errors.New("等待任务执行超时")
	})
	t.Cleanup(func() { SetJobWaiter(nil) })

	out, err := Run(`
local r, err = runJobWait("slow", {}, 100)
if err ~= nil then return { timedout = true } end
return { timedout = false }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["timedout"] != true {
		t.Fatalf("应把超时交给脚本: %v", m)
	}
}

// TestScriptWithoutJobWaiter 没装钩子时 runJobWait 不存在。
func TestScriptWithoutJobWaiter(t *testing.T) {
	SetJobWaiter(nil)

	out, err := Run(`return { has = (runJobWait ~= nil) }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["has"] != false {
		t.Fatalf("未安装钩子时不应暴露 runJobWait: %v", m)
	}
}

// TestScriptSend 接缝可以直接发报文（握手/心跳当场回）。
func TestScriptSend(t *testing.T) {
	type sent struct {
		topic   string
		payload string
	}
	var got []sent

	SetSender(func(topic string, payload []byte) error {
		got = append(got, sent{topic, string(payload)})
		return nil
	})
	t.Cleanup(func() { SetSender(nil) })

	_, err := Run(`
send("grid/reply", { device = "WJ-01", ok = true })
send({ device = "WJ-02" })
send("raw/frame", "HELLO-0123")
return { ok = true }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}

	if len(got) != 3 {
		t.Fatalf("应发出 3 条，实际 %d", len(got))
	}
	if got[0].topic != "grid/reply" {
		t.Fatalf("主题 = %q", got[0].topic)
	}
	if !strings.Contains(got[0].payload, `"device":"WJ-01"`) {
		t.Fatalf("对象应序列化成 JSON: %s", got[0].payload)
	}
	if got[1].topic != "" {
		t.Fatalf("单参数应走默认主题，实际 %q", got[1].topic)
	}
	// 字符串原样发：私有协议常回非 JSON 的定长报文
	if got[2].payload != "HELLO-0123" {
		t.Fatalf("字符串不该被 JSON 包装: %q", got[2].payload)
	}
}

// TestScriptSendError 发送失败要把原因交给脚本。
func TestScriptSendError(t *testing.T) {
	SetSender(func(string, []byte) error { return errors.New("北向通道未就绪") })
	t.Cleanup(func() { SetSender(nil) })

	out, err := Run(`
local ok, e = send("t", { a = 1 })
if ok == nil then return { failed = true } end
return { failed = false }`, nil)
	if err != nil {
		t.Fatalf("脚本不该失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["failed"] != true {
		t.Fatalf("应把发送失败交给脚本: %v", m)
	}
}

// TestScriptWithoutSender 没装钩子时 send 不存在。
func TestScriptWithoutSender(t *testing.T) {
	SetSender(nil)

	out, err := Run(`return { has = (send ~= nil) }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["has"] != false {
		t.Fatalf("未安装钩子时不应暴露 send: %v", m)
	}
}

// ---- 会话 ----

// TestSessionAcrossRuns 会话变量跨脚本执行保留（stateful 协议的前提）。
func TestSessionAcrossRuns(t *testing.T) {
	OpenSession("conn-1", "10.0.0.9:5123")
	t.Cleanup(CloseSession)

	// 第一帧：握手开始
	out, err := Run(`
if session.stage == nil then
  session.stage = "hello"
  return { stage = session.stage, remote = session.remote }
end
return { stage = session.stage }`, nil)
	if err != nil {
		t.Fatalf("第一帧失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["stage"] != "hello" || m["remote"] != "10.0.0.9:5123" {
		t.Fatalf("握手状态没写进会话: %v", m)
	}

	// 第二帧：读到上一帧留下的状态
	out2, err := Run(`
if session.stage == "hello" then
  session.stage = "ready"
end
return { stage = session.stage }`, nil)
	if err != nil {
		t.Fatalf("第二帧失败: %v", err)
	}
	m2, _ := out2.(map[string]any)
	if m2["stage"] != "ready" {
		t.Fatalf("会话状态没跨帧保留: %v", m2)
	}
}

// TestSessionResetOnReconnect 重连后是全新会话，不留鉴权残留。
func TestSessionResetOnReconnect(t *testing.T) {
	OpenSession("conn-1", "a")
	Run(`session.authed = true; return {}`, nil)

	OpenSession("conn-2", "b")
	t.Cleanup(CloseSession)

	out, err := Run(`return { authed = session.authed, id = session.id }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["authed"] != nil {
		t.Fatalf("重连后不该带着上一轮的鉴权状态: %v", m)
	}
	if m["id"] != "conn-2" {
		t.Fatalf("会话 id = %v", m["id"])
	}
}

// TestSessionAbsentWithoutConnection 没有连接时 session 为 nil，脚本要能判断。
func TestSessionAbsentWithoutConnection(t *testing.T) {
	CloseSession()

	out, err := Run(`return { has = (session ~= nil) }`, nil)
	if err != nil {
		t.Fatalf("脚本失败: %v", err)
	}
	m, _ := out.(map[string]any)
	if m["has"] != false {
		t.Fatalf("无连接时 session 应为 nil: %v", m)
	}
}

// TestSessionReadonlyFields 只读字段不能被脚本覆盖。
func TestSessionReadonlyFields(t *testing.T) {
	OpenSession("c", "r")
	t.Cleanup(CloseSession)

	if _, err := Run(`session.id = "hacked" return {}`, nil); err == nil {
		t.Fatal("只读字段应报错")
	}
}

// ---- 帧类型声明 ----

// framedCodec 声明自己支持的帧类型。
type framedCodec struct{}

func (framedCodec) Name() string { return "framed-test" }

func (framedCodec) Parse(frame []byte) (string, []byte, error) { return "x", frame, nil }

func (framedCodec) Build(_ string, payload []byte) ([]byte, error) { return payload, nil }

func (framedCodec) Frames() []FrameType {
	return []FrameType{
		{Kind: "hello", Name: "握手"},
		{Kind: "data", Name: "数据"},
	}
}

// TestFramesOf 协议声明了帧类型就列出来，没声明返回 nil。
func TestFramesOf(t *testing.T) {
	if got := FramesOf(framedCodec{}); len(got) != 2 || got[0].Kind != "hello" {
		t.Fatalf("帧类型 = %+v", got)
	}

	line, _ := CodecByName("line")
	if got := FramesOf(line); len(got) != 0 {
		t.Fatalf("通用协议不该声明帧类型: %+v", got)
	}
}

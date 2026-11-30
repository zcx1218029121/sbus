package north

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"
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

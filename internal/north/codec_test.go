package north

import (
	"bufio"
	"bytes"
	"errors"
	"strings"
	"testing"
)

// TestLineCodec 行分隔：一行一条，忽略空行，编码补换行。
func TestLineCodec(t *testing.T) {
	c, err := CodecByName("line")
	if err != nil {
		t.Fatalf("取 codec 失败: %v", err)
	}

	r := bufio.NewReader(strings.NewReader("{\"a\":1}\n\n{\"b\":2}\n"))
	for _, want := range []string{`{"a":1}`, `{"b":2}`} {
		got, err := c.Decode(r)
		if err != nil {
			t.Fatalf("解码失败: %v", err)
		}
		if string(got) != want {
			t.Fatalf("解出 %q，期望 %q", got, want)
		}
	}

	enc, err := c.Encode([]byte(`{"a":1}`))
	if err != nil || string(enc) != "{\"a\":1}\n" {
		t.Fatalf("编码结果 %q err=%v", enc, err)
	}
}

// TestLenPrefixCodec 长度前缀：4 字节大端 + 正文，往返一致。
func TestLenPrefixCodec(t *testing.T) {
	c, err := CodecByName("len4")
	if err != nil {
		t.Fatalf("取 codec 失败: %v", err)
	}

	payload := []byte(`{"grid":"frame-1"}`)
	frame, err := c.Encode(payload)
	if err != nil {
		t.Fatalf("编码失败: %v", err)
	}
	if len(frame) != 4+len(payload) {
		t.Fatalf("帧长 %d", len(frame))
	}

	got, err := c.Decode(bufio.NewReader(bytes.NewReader(frame)))
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("往返不一致: %q", got)
	}
}

// TestLenPrefixCodecRejectsHuge 超大长度要拒绝，避免按对端给的数字分配内存。
func TestLenPrefixCodecRejectsHuge(t *testing.T) {
	c, _ := CodecByName("len4")
	frame := []byte{0x7F, 0xFF, 0xFF, 0xFF} // 约 2GB
	if _, err := c.Decode(bufio.NewReader(bytes.NewReader(frame))); err == nil {
		t.Fatal("超大长度应被拒绝")
	}
}

// stxCodec 自定义协议：STX(0x02) + 正文 + ETX(0x03)。
//
// 用它证明"解析协议可挂载"：链路不认识 STX/ETX，注册进来就能用。
type stxCodec struct{}

func (stxCodec) Name() string { return "stx" }

func (stxCodec) Decode(r *bufio.Reader) ([]byte, error) {
	b, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	if b != 0x02 {
		return nil, errUnexpectedStart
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

func (stxCodec) Encode(payload []byte) ([]byte, error) {
	out := make([]byte, 0, len(payload)+2)
	out = append(out, 0x02)
	out = append(out, payload...)
	return append(out, 0x03), nil
}

var errUnexpectedStart = errors.New("帧起始字节不是 STX")

// TestCustomCodecPluggable 注册自定义协议后，链路能用它收发。
func TestCustomCodecPluggable(t *testing.T) {
	RegisterCodec(stxCodec{})

	c, err := CodecByName("stx")
	if err != nil {
		t.Fatalf("自定义协议未注册成功: %v", err)
	}
	if c.Name() != "stx" {
		t.Fatalf("名字 = %q", c.Name())
	}

	frame, _ := c.Encode([]byte(`{"x":1}`))
	if len(frame) != 9 || frame[0] != 0x02 || frame[8] != 0x03 {
		t.Fatalf("帧不对: % x", frame)
	}

	got, err := c.Decode(bufio.NewReader(bytes.NewReader(frame)))
	if err != nil || string(got) != `{"x":1}` {
		t.Fatalf("解出 %q err=%v", got, err)
	}
}

// TestCodecByNameUnknown 未知协议要给出可用列表，别只说"找不到"。
func TestCodecByNameUnknown(t *testing.T) {
	_, err := CodecByName("nope")
	if err == nil {
		t.Fatal("未知协议应报错")
	}
	if !strings.Contains(err.Error(), "line") {
		t.Fatalf("错误信息应列出可用协议: %v", err)
	}
}

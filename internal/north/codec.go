package north

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Framer 拆包 / 封包：字节流 ↔ 帧。
//
// 它只关心"哪里是一条报文的边界"，以及转义、校验、长度这类物理层问题，
// 不关心帧里装的是什么协议。同一个 Framer 可以配不同的 Codec。
type Framer interface {
	// ReadFrame 从流里读出一个完整帧。返回 io.EOF 表示对端正常关闭。
	ReadFrame(r *bufio.Reader) ([]byte, error)
	// WriteFrame 把一帧编成可发送的字节。
	WriteFrame(frame []byte) ([]byte, error)
}

// Codec 解析协议：帧 ↔ 报文。
//
// 它负责帧内的字段布局与帧类型；分帧交给 Framer。
// 把两者分开，才能自由组合：例如"4 字节长度前缀分帧 + 自定义 TLV 报文"，
// 或者"行分帧 + JSON 报文"。
type Codec interface {
	// Name 注册名，配置里用它选择
	Name() string
	// Parse 把一个完整帧解析成帧类型与报文内容。
	//
	// kind 非空时会被拼成逻辑主题 "通道/kind"，入站规则据此只接某类帧。
	// payload 是交给接缝（Lua）的内容，通常就是 JSON。
	Parse(frame []byte) (kind string, payload []byte, err error)
	// Build 把报文内容编成一帧。
	Build(kind string, payload []byte) (frame []byte, err error)
}

// FramedCodec 自带分帧的 Codec（可选实现）。
//
// 不实现它就用默认的行分帧；实现了就用它自己的，适合 STX/ETX、
// 带转义、带校验这类私有帧格式。
type FramedCodec interface {
	Codec
	Framer() Framer
}

// ---- 注册表 ----

var (
	codecMu sync.RWMutex
	codecs  = map[string]Codec{}
)

// RegisterCodec 注册解析协议。重名覆盖。
func RegisterCodec(c Codec) {
	codecMu.Lock()
	codecs[strings.ToLower(c.Name())] = c
	codecMu.Unlock()
}

// CodecByName 按名字取解析协议；name 为空时用默认的 line。
func CodecByName(name string) (Codec, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		n = "line"
	}
	codecMu.RLock()
	c, ok := codecs[n]
	codecMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("未知的解析协议 %q（可用：%s）", name, strings.Join(CodecNames(), ", "))
	}
	return c, nil
}

// CodecNames 已注册的协议名，便于报错与前端提示。
func CodecNames() []string {
	codecMu.RLock()
	defer codecMu.RUnlock()
	out := make([]string, 0, len(codecs))
	for n := range codecs {
		out = append(out, n)
	}
	return out
}

// FramerOf 取 codec 的拆包器；没自带就用行分帧。
func FramerOf(c Codec) Framer {
	if fc, ok := c.(FramedCodec); ok {
		if f := fc.Framer(); f != nil {
			return f
		}
	}
	return LineFramer{}
}

// ---- 内置拆包器 ----

// LineFramer 行分帧：一行一帧，\n 结尾。
type LineFramer struct{}

// ReadFrame 读一行，跳过空行。
func (LineFramer) ReadFrame(r *bufio.Reader) ([]byte, error) {
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			if err == io.EOF && len(line) > 0 {
				return trimEOL(line), nil
			}
			return nil, err
		}
		if b := trimEOL(line); len(b) > 0 {
			return b, nil
		}
	}
}

// WriteFrame 补一个换行。
func (LineFramer) WriteFrame(frame []byte) ([]byte, error) {
	out := make([]byte, 0, len(frame)+1)
	out = append(out, frame...)
	return append(out, '\n'), nil
}

// Len4Framer 长度前缀分帧：4 字节大端长度 + 帧。
type Len4Framer struct{}

// ReadFrame 读长度前缀再读正文。
func (Len4Framer) ReadFrame(r *bufio.Reader) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := int(hdr[0])<<24 | int(hdr[1])<<16 | int(hdr[2])<<8 | int(hdr[3])
	if n <= 0 {
		return nil, errors.New("长度前缀非法")
	}
	if n > 64<<20 {
		return nil, fmt.Errorf("报文过大: %d 字节", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// WriteFrame 加 4 字节长度前缀。
func (Len4Framer) WriteFrame(frame []byte) ([]byte, error) {
	n := len(frame)
	out := make([]byte, 4+n)
	out[0] = byte(n >> 24)
	out[1] = byte(n >> 16)
	out[2] = byte(n >> 8)
	out[3] = byte(n)
	copy(out[4:], frame)
	return out, nil
}

func trimEOL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}

// ---- 内置解析协议 ----

// rawCodec 报文就是帧内容，不做字段解析。
//
// 行分帧与长度前缀分帧都属于这一类：帧里直接是 JSON，交给接缝处理。
type rawCodec struct {
	name   string
	framer Framer
}

func (c rawCodec) Name() string { return c.name }

func (c rawCodec) Parse(frame []byte) (string, []byte, error) { return "", frame, nil }

func (c rawCodec) Build(_ string, payload []byte) ([]byte, error) { return payload, nil }

func (c rawCodec) Framer() Framer { return c.framer }

func init() {
	RegisterCodec(rawCodec{name: "line", framer: LineFramer{}})
	RegisterCodec(rawCodec{name: "len4", framer: Len4Framer{}})
}

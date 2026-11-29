package north

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Codec 解析协议：把字节流切成一条条报文，也能把报文编回字节。
//
// 裸 TCP 只负责连接；"这一串字节怎么算一条报文"是协议的事。
// 电网协议、私有订阅协议各写一个 Codec 注册进来即可，
// 连接层与上层（seam / 编排）都不用改。
//
// 分工：
//
//	Codec.Decode  bytes -> 一条报文（JSON 字节，或原文交给接缝）
//	Codec.Encode  报文 -> bytes
//	seam          报文 <-Lua-> 标准任务 / 平台格式
type Codec interface {
	// Name 注册名，配置里用它选择，如 line / len2
	Name() string
	// Decode 从流里读出一条完整报文。返回 io.EOF 表示对端正常关闭。
	Decode(r *bufio.Reader) ([]byte, error)
	// Encode 把一条报文编成字节。
	Encode(payload []byte) ([]byte, error)
}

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

// LineCodec 行分隔 JSON：一行一条报文，\n 结尾。
//
// 文本协议便于抓包排查，适合大多数平台。
type LineCodec struct{}

// Name 实现 Codec。
func (LineCodec) Name() string { return "line" }

// Decode 读一行。空行跳过。
func (LineCodec) Decode(r *bufio.Reader) ([]byte, error) {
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

// Encode 补一个换行。
func (LineCodec) Encode(payload []byte) ([]byte, error) {
	out := make([]byte, 0, len(payload)+1)
	out = append(out, payload...)
	return append(out, '\n'), nil
}

func trimEOL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}

// LenPrefixCodec 长度前缀分帧：4 字节大端长度 + 报文。
//
// 二进制协议常用这种分帧，报文本身可能是 JSON，也可能是需要
// 交给接缝再解的自定义格式。
type LenPrefixCodec struct{}

// Name 实现 Codec。
func (LenPrefixCodec) Name() string { return "len4" }

// Decode 读 4 字节长度再读正文。
func (LenPrefixCodec) Decode(r *bufio.Reader) ([]byte, error) {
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

// Encode 加 4 字节长度前缀。
func (LenPrefixCodec) Encode(payload []byte) ([]byte, error) {
	n := len(payload)
	out := make([]byte, 4+n)
	out[0] = byte(n >> 24)
	out[1] = byte(n >> 16)
	out[2] = byte(n >> 8)
	out[3] = byte(n)
	copy(out[4:], payload)
	return out, nil
}

func init() {
	RegisterCodec(LineCodec{})
	RegisterCodec(LenPrefixCodec{})
}

package decoder

import (
	"bufio"
	"net"
	"trcb"
)

type Conn interface {
	net.Conn
	// 读取解析过的协议Frame
	ReadFrame() (trcb.Frame, error)
	// 写入协议frame
	WriteFrame([]byte) error
	//flush
	Flush() error
	// Close 关闭连接 同时关闭 ReadLoop
	Close() error
	GetRd() *bufio.Reader
}

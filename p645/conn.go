package p645

import (
	"bufio"
	"net"
	"trcb"
)

var _ trcb.Conn = (*Conn)(nil)

// 645协议 扩展包
type Conn struct {
	net.Conn
	rd *bufio.Reader
	wr *bufio.Writer
}

// 注册连接升级器
func init() {
	trcb.Registration("645", func(rawConn net.Conn) trcb.Conn {
		return NewConn(rawConn)
	})
}

func NewConn(conn net.Conn) trcb.Conn {
	return &Conn{
		Conn: conn,
		rd:   bufio.NewReaderSize(conn, 4096),
		wr:   bufio.NewWriterSize(conn, 1024),
	}
}

func (c *Conn) Flush() error {
	return c.wr.Flush()
}

// do ping but noting
func (c *Conn) Ping() error {
	// do noting
	return nil
}

// ReadFrame implements trcb.Conn.
func (c *Conn) ReadFrame() (trcb.LogicFrame, error) {
	panic("unimplemented")
}

// WriteFrame implements trcb.Conn.
func (c *Conn) WriteFrame(trcb.LogicFrame) error {
	panic("unimplemented")
}

package p698

import (
	"bufio"
	"net"
	"trcb"
)

// 698 驱动
var _ trcb.Conn = (*Conn)(nil)

type Conn struct {
	net.Conn
	rd *bufio.Reader
	wr *bufio.Writer
}

func init() {
	trcb.Registration("698", func(rawConn net.Conn) trcb.Conn {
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

// Flush implements trcb.Conn.
func (*Conn) Flush() error {
	panic("unimplemented")
}

// Ping implements trcb.Conn.
func (*Conn) Ping() error {
	panic("unimplemented")
}

// ReadFrame implements trcb.Conn.
func (*Conn) ReadFrame() (trcb.LogicFrame, error) {
	panic("unimplemented")
}

// WriteFrame implements trcb.Conn.
func (*Conn) WriteFrame(trcb.LogicFrame) error {
	panic("unimplemented")
}

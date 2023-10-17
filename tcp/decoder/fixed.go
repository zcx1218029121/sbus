package decoder

import (
	"bufio"
	"net"
	"trcb"
)

// 定长报文拆包器
// @loafer
var _ trcb.Conn = (*FixedConn)(nil)
var _ trcb.Frame = (*Frame)(nil)

type Frame struct {
	Payload []byte
}

// GetPayload implements zim.Frame
func (f *Frame) GetPayload() []byte {
	return f.Payload
}

// SetPayload implements zim.Frame
func (f *Frame) SetPayload(payload []byte) {
	f.Payload = payload
}

type FixedConn struct {
	net.Conn
	rd          *bufio.Reader
	wr          *bufio.Writer
	FixedLength uint64
}

// GetRd implements trcb.Conn.
func (c *FixedConn) GetRd() *bufio.Reader {
	return c.rd
}

func NewFixedLengthConn(conn net.Conn, FixedLength uint64) trcb.Conn {
	return &FixedConn{
		Conn:        conn,
		FixedLength: FixedLength,
		rd:          bufio.NewReaderSize(conn, 4096),
		wr:          bufio.NewWriterSize(conn, 1024),
	}
}
func NewFixedLengthConnWithRW(FixedLength uint64, conn net.Conn, rd *bufio.Reader, wr *bufio.Writer) trcb.Conn {
	return &FixedConn{
		Conn:        conn,
		rd:          rd,
		wr:          wr,
		FixedLength: FixedLength,
	}
}

// Flush implements zim.Conn
func (c *FixedConn) Flush() error {
	return c.wr.Flush()
}

// ReadFrame implements zim.Conn
func (c *FixedConn) ReadFrame() (trcb.Frame, error) {
	var payload = make([]byte, c.FixedLength)
	_, err := c.rd.Read(payload)
	if err != nil {
		return nil, err
	}

	// 读取正常长度
	return &Frame{
		Payload: payload,
	}, nil
}

// 写的包只负责进行写 不负责封包
func (c *FixedConn) WriteFrame(payload []byte) error {
	_, err := c.Write(payload)
	return err
}

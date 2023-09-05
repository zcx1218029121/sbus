package decoder

import (
	"bufio"
	"net"
	"trcb"
)

/**
  Delimiter 基于分割符的拆包器
**/
var _ trcb.Conn = (*DelimiterBasedFrameConn)(nil)

type DelimiterBasedFrameConn struct {
	net.Conn
	rd    *bufio.Reader
	wr    *bufio.Writer
	delim byte
}

// GetRd implements trcb.Conn.
func (c *DelimiterBasedFrameConn) GetRd() *bufio.Reader {
	return c.rd
}

func NewDelimiterBasedFrameConn(conn net.Conn, delim byte) trcb.Conn {
	return NewDelimiterBasedFrameConnWithRW(delim, conn, bufio.NewReaderSize(conn, 4096), bufio.NewWriterSize(conn, 1024))

}
func NewDelimiterBasedFrameConnWithRW(delim byte, conn net.Conn, rd *bufio.Reader, wr *bufio.Writer) trcb.Conn {
	return &DelimiterBasedFrameConn{
		Conn:  conn,
		rd:    rd,
		wr:    wr,
		delim: delim,
	}
}

// Flush implements zim.Conn
func (c *DelimiterBasedFrameConn) Flush() error {
	return c.wr.Flush()
}

// ReadFrame implements zim.Conn
func (c *DelimiterBasedFrameConn) ReadFrame() (trcb.Frame, error) {
	br := bufio.NewReader(c.rd)
	payload, err := br.ReadSlice(c.delim)
	if err != nil {
		return nil, err
	}
	return &Frame{
		Payload: payload,
	}, nil

}

// WriteFrame implements zim.Conn
// 为保持一致性 这里也不做任何操作
func (c *DelimiterBasedFrameConn) WriteFrame(payload []byte) error {
	_, err := c.Write(payload)
	return err
}

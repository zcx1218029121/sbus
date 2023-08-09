package g698

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"trcb"
	"trcb/logger"
)

// 698 驱动
var _ trcb.Conn = (*Conn)(nil)
var log = logger.WithField("model", "📨")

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

func (c *Conn) Flush() error {
	return c.wr.Flush()
}

// Ping implements trcb.Conn.
func (*Conn) Ping() error {
	return nil
}

// ReadFrame implements trcb.Conn.
func (c *Conn) ReadFrame() (trcb.LogicFrame, error) {
	head := make([]byte, 3)
	_, err := io.ReadAtLeast(c.rd, head, 3)
	if err != nil {
		return trcb.LogicFrame{}, err
	}
	bf := bytes.NewBuffer(head)
	{
		var start byte
		_ = Read(bf, &start)

		if start != Start {
			return trcb.LogicFrame{}, errors.New("magic number Is not correct except 0x68  ")
		}
	}
	var ldata uint16
	_ = binary.Read(bf, binary.LittleEndian, &ldata)
	l := &Len{Data: ldata}

	dataLen := l.GetFrameLen() - 1

	protocol := make([]byte, dataLen)

	_, err = io.ReadAtLeast(c.rd, protocol, int(dataLen))
	if err != nil {
		return trcb.LogicFrame{}, err
	}

	if protocol[dataLen-1] != End {
		return trcb.LogicFrame{}, errors.New("magic number end Is not correct except 0x16  ")
	}
	//处理拆包
	log.Debugf("⬅️ [% x]", protocol)

	return trcb.LogicFrame{}, nil

}

// WriteFrame implements trcb.Conn.
func (*Conn) WriteFrame(trcb.LogicFrame) error {
	panic("unimplemented")
}
func Read(buffer *bytes.Buffer, data interface{}) error {
	return binary.Read(buffer, binary.BigEndian, data)
}

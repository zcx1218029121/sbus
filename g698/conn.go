package g698

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"trcb"
	"trcb/g698/choice"
)

// 698 驱动
var _ trcb.Conn = (*Conn)(nil)

type Conn struct {
	net.Conn
	rd   *bufio.Reader
	wr   *bufio.Writer
	meta trcb.Meta
}

// GetMeta implements trcb.Conn.
func (c *Conn) GetMeta() trcb.Meta {
	return c.meta
}

func init() {
	trcb.Registration("698", func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return NewConn(rawConn, meta)
	})
}

func NewConn(conn net.Conn, meta trcb.Meta) trcb.Conn {
	return &Conn{
		Conn: conn,
		rd:   bufio.NewReaderSize(conn, 4096),
		wr:   bufio.NewWriterSize(conn, 1024),
		meta: meta,
	}
}

func (c *Conn) Flush() error {
	return c.wr.Flush()
}

// Ping implements trcb.Conn.
func (*Conn) Ping() error {
	return nil
}

//0x0000   读取 item code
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

	f, err := DecodeFrame(bytes.NewBuffer(protocol))
	if err != nil {
		return trcb.LogicFrame{}, err
	}

	if f.GetApdu().GetChoice() == choice.GetResponseNormalList {
		// build logic 协议

	}

	return trcb.LogicFrame{}, nil

}

// 写入Frame
func (*Conn) WriteFrame(frame trcb.LogicFrame) error {
	panic("unimplemented")
}
func Read(buffer *bytes.Buffer, data interface{}) error {
	return binary.Read(buffer, binary.BigEndian, data)
}

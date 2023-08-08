package p645

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"trcb"
	"trcb/logger"
)

var _ trcb.Conn = (*Conn)(nil)
var _ PrefixHandler = (*DefaultPrefixHandler)(nil)

// 645协议 扩展包
type Conn struct {
	net.Conn
	rd *bufio.Reader
	wr *bufio.Writer
	PrefixHandler
}

var log = logger.WithField("model", "📨")

// 注册连接升级器
func init() {
	trcb.Registration("645", func(rawConn net.Conn) trcb.Conn {
		return NewConn(rawConn)
	})
}

func NewConn(conn net.Conn) trcb.Conn {

	return &Conn{
		Conn:          conn,
		rd:            bufio.NewReaderSize(conn, 4096),
		wr:            bufio.NewWriterSize(conn, 1024),
		PrefixHandler: &DefaultPrefixHandler{},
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
	fe, err := c.DecodePrefix(c.rd)
	if err != nil {
		log.Error(err.Error())
		return trcb.LogicFrame{}, err
	}
	head := make([]byte, 10)
	size, err := io.ReadAtLeast(c.rd, head, 10)
	if err != nil || size != 10 {
		return trcb.LogicFrame{}, err
	}
	expLen := head[9] + 2
	playLoad := make([]byte, expLen)
	if _, err := io.ReadAtLeast(c.rd, playLoad, int(expLen)); err != nil {
		return trcb.LogicFrame{}, err
	}
	//拆包器重新实现
	content := append(head, playLoad...)
	log.Debugf("⬅️[% x]", append(fe, content...))
	var cs uint8
	for _, v := range content[:len(content)-2] {
		cs += v
	}
	if cs != content[len(content)-2] {
		return trcb.LogicFrame{}, errors.New("cs errors")
	}
	decode, err := Decode(bytes.NewBuffer(content))
	if err != nil {
		return trcb.LogicFrame{}, err
	}
	rd := decode.Data.(*ReadData)
	resp := &trcb.Device{ID: decode.Address.GetStrAddress(LittleEndian), Points: []trcb.Point{
		{ID: rd.GetDataTypeStr(), Type: trcb.FLOAT64, Value: rd.GetFloat64Value(), StrValue: rd.GetValue()},
	}}
	data, err := json.Marshal(resp)
	if err != nil {
		return trcb.LogicFrame{}, err
	}

	return trcb.LogicFrame{Cmd: "read", PayLoad: string(data)}, nil

}

// WriteFrame implements trcb.Conn.
func (c *Conn) WriteFrame(trcb.LogicFrame) error {
	panic("unimplemented")
}

type DefaultPrefixHandler struct{}

func (h *DefaultPrefixHandler) EncodePrefix(buffer *bytes.Buffer) error {
	return nil
}
func (h *DefaultPrefixHandler) DecodePrefix(reader io.Reader) ([]byte, error) {
	return nil, nil
}

package p645

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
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
	meta trcb.Meta
}

// GetMeta implements trcb.Conn.
func (c *Conn) GetMeta() trcb.Meta {
	return c.meta
}

var log = logger.WithField("model", "📨")

// 注册连接升级器
func init() {
	trcb.Registration("645", func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return NewConn(rawConn, meta)
	})
}

func NewConn(conn net.Conn, meta trcb.Meta) trcb.Conn {
	return &Conn{
		Conn:          conn,
		rd:            bufio.NewReaderSize(conn, 4096),
		wr:            bufio.NewWriterSize(conn, 1024),
		PrefixHandler: &DefaultPrefixHandler{},
		meta:          meta,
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

	return trcb.LogicFrame{Cmd: trcb.Read, PayLoad: string(data)}, nil

}

// WriteFrame implements trcb.Conn.
func (c *Conn) WriteFrame(frame trcb.LogicFrame) error {
	// 检查下发的逻辑协议

	if frame.PayLoad == "" {
		log.Warn("no payload ")
		return nil
	}
	// trcb 连接
	req := &trcb.Device{}

	err := json.Unmarshal([]byte(frame.PayLoad), &req)
	// 645 只支持 一个 point 下发
	if err != nil {
		return err
	}
	if len(req.Points) > 1 || len(req.Points) == 0 {
		return errors.New("not supported Multiple or nil points ")
	}
	// 下发读请求
	bf := bytes.NewBuffer(make([]byte, 0))
	err = c.EncodePrefix(bf)
	if err != nil {
		return err
	}
	// 数据点位值为16进制
	item, err := strconv.ParseInt(req.Points[0].ID, 16, 64)
	if err != nil {
		return err
	}
	if frame.Cmd == trcb.Read {
		read := ReadRequest(NewAddress(req.ID, LittleEndian), int32(item))
		err = read.Encode(bf)
		if err != nil {
			return err
		}
		_, err = c.wr.Write(bf.Bytes())
		if err != nil {
			return err
		}
	}
	if frame.Cmd == trcb.Write {
		op, err := strconv.ParseInt(c.meta["op"], 10, 64)
		if err != nil {
			op = 0
		}
		pw, err := strconv.ParseInt(c.meta["pw"], 10, 64)
		if err != nil {
			pw = 0
		}
		write := WriteRequest(NewAddress(req.ID, LittleEndian), int32(item), []byte{1}, uint32(pw), uint32(op))
		err = write.Encode(bf)
		if err != nil {
			return err
		}
		_, err = c.wr.Write(bf.Bytes())
		if err != nil {
			return err
		}
	}
	return nil

}

type DefaultPrefixHandler struct{}

func (h *DefaultPrefixHandler) EncodePrefix(buffer *bytes.Buffer) error {
	return nil
}
func (h *DefaultPrefixHandler) DecodePrefix(reader io.Reader) ([]byte, error) {
	return nil, nil
}

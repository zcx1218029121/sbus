package dcu

import (
	"encoding/binary"
	"io"
)

const (
	CFrameLink = 0b01
	CPong      = 0b01_00
	// des 加密
	CDes    = 0b01_00_00
	CAes128 = 0b10_00_00
	//需要确认
	CNeedAck = 0b01_00_00_00
	//主站到dcu
	CResp = 0b10_00_00_00
)

var _ Packet = (*Control)(nil)

type Control struct {
	Value byte
}

func NewLinkControl(needAck bool, cmd bool) *Control {
	c := &Control{Value: CFrameLink}
	if needAck {
		c.NeedAck()
	}
	if cmd {
		c.SetState(CResp)
	}
	return c
}
func NewDataControl(needAck bool, cmd bool) *Control {
	c := &Control{}
	if needAck {
		c.NeedAck()
	}
	if cmd {
		c.SetState(CResp)
	}
	return c
}

// Decode implements pkt.Packet
func (c *Control) Decode(r io.Reader) error {
	err := binary.Read(r, binary.BigEndian, &c.Value)
	return err
}

// Encode implements pkt.Packet
func (c *Control) Encode(w io.Writer) error {
	err := binary.Write(w, binary.BigEndian, &c.Value)
	return err
}
func (c *Control) SetState(state byte) {
	c.Value = c.Value | state
}
func (c *Control) IsState(state byte) bool {
	return (c.Value & state) == state
}
func (c *Control) Reset() {
	c.Value = 0
}

// 心跳响应
func (c *Control) Pong() {
	c.SetState(CPong)
}
func (c *Control) FrameLink() {
	c.SetState(CFrameLink)
}
func (c *Control) NeedAck() {
	c.SetState(CNeedAck)
}

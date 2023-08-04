package modbus

import (
	"net"
	"trcb"
)

var _ trcb.ConnWapper = (*ModbusConn)(nil)

type ModbusConn struct {
	net.Conn
}

func Upgrade(rawConn net.Conn) trcb.ConnWapper {
	return &ModbusConn{Conn: rawConn}
}

// Flush implements trcb.ConnWapper.
func (*ModbusConn) Flush() error {
	panic("unimplemented")
}

// ReadFrame implements trcb.ConnWapper.
func (*ModbusConn) ReadFrame() (trcb.LogicFrame, error) {
	panic("unimplemented")
}

// Readloop implements trcb.ConnWapper.
func (*ModbusConn) Readloop(lst trcb.MessageListener) error {
	panic("unimplemented")
}

// WriteAndRead implements trcb.ConnWapper.
func (*ModbusConn) WriteAndRead(wf trcb.LogicFrame) (trcb.LogicFrame, error) {
	panic("unimplemented")
}

// WriteFrame implements trcb.ConnWapper.
func (*ModbusConn) WriteFrame(trcb.LogicFrame) error {
	panic("unimplemented")
}

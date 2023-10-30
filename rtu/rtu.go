package rtu

import (
	"net"
	"time"

	"github.com/tarm/serial"
)

var _ net.Conn = (*Conn)(nil)

// 把 serial.Port 封装成 模拟的 tcp
type Conn struct {
	*serial.Port
}

func DialTimeout(c *serial.Config, time time.Duration) (net.Conn, error) {
	c.ReadTimeout = time
	conn, err := serial.OpenPort(c)
	if err != nil {
		return nil, err
	}
	
	return &Conn{Port: conn}, nil
}

// LocalAddr implements net.Conn.
func (*Conn) LocalAddr() net.Addr {
	return &net.TCPAddr{}
}

// RemoteAddr implements net.Conn.
func (*Conn) RemoteAddr() net.Addr {
	return &net.TCPAddr{}
}

// SetDeadline implements net.Conn.
func (c *Conn) SetDeadline(t time.Time) error {
	return nil
}

// SetReadDeadline implements net.Conn.
func (*Conn) SetReadDeadline(t time.Time) error {
	return nil
}

// SetWriteDeadline implements net.Conn.
func (*Conn) SetWriteDeadline(t time.Time) error {
	return nil
}

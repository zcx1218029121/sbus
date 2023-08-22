package rtu

import (
	"net"
	"time"

	"github.com/tarm/serial"
)

var _ net.Conn = (*Conn)(nil)

type Conn struct {
	*serial.Port
}

// rtu拨号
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
	return nil
}

// RemoteAddr implements net.Conn.
func (*Conn) RemoteAddr() net.Addr {
	return nil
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

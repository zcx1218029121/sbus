package tcp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"trcb"
)

// 测试连接
func TestClient(t *testing.T) {
	serv, e := net.Listen("tcp", ":10089")
	if e != nil {
		panic(e)
	}
	defer serv.Close()
	go func() {
		for {
			conn, ce := serv.Accept()
			if ce != nil {
				break
			}
			go func(c net.Conn) {
				io.Copy(c, c)
				c.Close()
			}(conn)
		}
	}()
	c := NewClientWithProps("mock01", "mock", map[string]string{"protol": "mock"}, ClientOptions{})
	// 升级连接
	c.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return &MockConn{rawConn}
	})
	err := c.Connect("127.0.0.1:10089")
	if err != nil {
		t.Fatalf(err.Error())
	}
	for i := 0; i < 1000; i++ {
		err = c.Send(trcb.LogicFrame{Cmd: "report", PayLoad: "hello mocker"})
		if err != nil {
			t.Fatalf(err.Error())
		}
		f, err := c.Read()
		if err != nil {
			t.Fatalf(err.Error())
		}
		if f.PayLoad != "hello mocker" {
			t.Fatalf("decoder err")
		}

	}
	c.Close()

}

var _ trcb.Conn = (*MockConn)(nil)

//模拟连接
type MockConn struct {
	net.Conn
}

// GetMeta implements trcb.Conn.
func (*MockConn) GetMeta() trcb.Meta {
	panic("unimplemented")
}

// 连接的ping
func (c *MockConn) Ping() error {
	err := c.WriteFrame(trcb.LogicFrame{Cmd: "protol", PayLoad: "hello mocker"})
	if err != nil {
		return err
	}
	return nil
}

// Flush implements trcb.Conn.
func (c *MockConn) Flush() error {
	return nil
}

// ReadFrame implements trcb.Conn.
func (c *MockConn) ReadFrame() (trcb.LogicFrame, error) {
	var magic uint8
	err := binary.Read(c.Conn, binary.BigEndian, &magic)
	if err != nil {
		return trcb.LogicFrame{}, err
	}
	if magic != 0x69 {
		return trcb.LogicFrame{}, errors.New("magic is Not true")
	}
	var len uint8
	err = binary.Read(c.Conn, binary.BigEndian, &len)
	if err != nil {
		return trcb.LogicFrame{}, err
	}
	data := make([]byte, len)
	err = binary.Read(c.Conn, binary.BigEndian, &data)
	if err != nil {
		return trcb.LogicFrame{}, err
	}
	return trcb.LogicFrame{Cmd: "report", PayLoad: string(data)}, nil
}

// WriteFrame implements trcb.Conn.
func (c *MockConn) WriteFrame(frame trcb.LogicFrame) error {

	bf := bytes.NewBuffer(make([]byte, 0))

	err := binary.Write(bf, binary.BigEndian, uint8(0x69))
	if err != nil {
		return err
	}
	flen := len([]byte(frame.PayLoad))
	err = binary.Write(bf, binary.BigEndian, uint8(flen))
	if err != nil {
		return err
	}
	err = binary.Write(bf, binary.BigEndian, []byte(frame.PayLoad))
	if err != nil {
		return err
	}
	err = binary.Write(c.Conn, binary.BigEndian, bf.Bytes())
	if err != nil {
		return err
	}
	return nil
}

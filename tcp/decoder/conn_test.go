package decoder

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

type MockConn struct {
	net.Conn
	data string
}

func (c *MockConn) Read(b []byte) (n int, err error) {
	result, err := hex.DecodeString(c.data)
	if err != nil {
		return 0, err
	}
	copy(b, result)
	// mock dely
	time.Sleep(100 * time.Millisecond)
	return len(result), nil
}

func TestLengthFileConninitialBytesToStrip2(t *testing.T) {
	data := "01032c00000000000000000000000000000000000000000000000000000000000000000000000000000000000000007859"
	c := NewLengthFieldBasedConn(&MockConn{data: data}, 2, 65535, 1, 2, 0, binary.BigEndian)
	f, err := c.ReadFrame()
	if err != nil {
		t.Fatalf(err.Error())
	}

	if hex.EncodeToString(f.GetPayload()) != data {
		t.Fatalf("got [%s] want [%s] ", hex.EncodeToString(f.GetPayload()), data)
	}

}
func TestLengt645(t *testing.T) {
	data := "68640022200300689107333436353333337c16"
	c := NewLengthFieldBasedConn(&MockConn{data: data}, 9, 255, 1, 2, 0, binary.BigEndian)
	f, err := c.ReadFrame()
	if err != nil {
		t.Fatalf(err.Error())
	}

	if hex.EncodeToString(f.GetPayload()) != data {
		t.Fatalf("got [%s] want [%s] ", hex.EncodeToString(f.GetPayload()), data)
	}

}
func TestLengthFileConninitialBytesToStrip(t *testing.T) {
	c := NewLengthFieldBasedConn(&MockConn{data: "686868000C01020304050607080910121314"}, 3, 65535, 2, 0, 3, binary.BigEndian)
	f, err := c.ReadFrame()
	if err != nil {
		t.Fatalf(hex.EncodeToString(f.GetPayload()))
	}

}
func TestLengthFileConninitialBytesToStrip5(t *testing.T) {
	c := NewLengthFieldBasedConn(&MockConn{data: "686868000000000C01020304050607080910121314"}, 3, 65535, 5, 0, 3, binary.BigEndian)
	f, err := c.ReadFrame()
	if err != nil {
		t.Fatalf(hex.EncodeToString(f.GetPayload()))
	}

}
func TestLengthFileConninitialBytesToStripAndAujst(t *testing.T) {
	c := NewLengthFieldBasedConn(&MockConn{data: "00000CCAFE0102030405060708091011121314"}, 0, 65535, 3, 2, 0, binary.BigEndian)
	f, _ := c.ReadFrame()
	if hex.EncodeToString(f.GetPayload()) != "00000ccafe010203040506070809101112" {
		t.Fatalf(hex.EncodeToString(f.GetPayload()))
	}

}

func TestDelimiter(t *testing.T) {

	var tests []struct {
		Name string
		Data string
		Exp  string
	}
	testDataInit("/delimiter.json", &tests)
	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			c := NewDelimiterBasedFrameConn(&MockConn{data: tt.Data}, 0x16)
			f, _ := c.ReadFrame()
			if hex.EncodeToString(f.GetPayload()) != tt.Exp {
				t.Fatalf("fatal %s   exp %s but get %s", tt.Name, tt.Exp, hex.EncodeToString(f.GetPayload()))
			}
		})
	}
}
func TestFixedLengthConn(t *testing.T) {
	var tests []struct {
		Name  string
		Data  string
		Exp   string
		Count int
		Size  int
	}
	err := testDataInit("/fixed.json", &tests)
	if err != nil {
		t.Fatalf(err.Error())
	}
	for _, tt := range tests {
		t.Run(tt.Name, func(t *testing.T) {
			c := NewFixedLengthConn(&MockConn{data: tt.Data}, uint64(tt.Size))
			for i := 0; i < tt.Count-1; i++ {
				_, err = c.ReadFrame()
				if err != nil {
					t.Fatalf(err.Error())
				}
			}
			f, err := c.ReadFrame()
			if err != nil {
				t.Fatalf(err.Error())
			}
			if hex.EncodeToString(f.GetPayload()) != tt.Exp {
				t.Fatalf("fatal %s   exp %s but get %s", tt.Name, tt.Exp, hex.EncodeToString(f.GetPayload()))
			}
		})
	}
}
func testDataInit(filename string, tests interface{}) error {
	f, err := os.Open("./testdate" + filename)
	if err != nil {
		return err
	}
	mock, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	err = json.Unmarshal(mock, tests)
	if err != nil {
		return err
	}
	return nil
}
func TestLengthFileConninitialBytesToStrip5WithPrifx(t *testing.T) {
	rawConn := NewLengthFieldBasedConn(&MockConn{data: "fefefefefefefe686868000000000C01020304050607080910121314"}, 3, 65535, 5, 0, 3, binary.BigEndian)
	c := PrefixConn{Conn: rawConn, Start: 0x68}

	f, err := c.ReadFrame()
	if err != nil {
		t.Fatalf(hex.EncodeToString(f.GetPayload()))
	}

}

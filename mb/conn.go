package mb

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"trcb"
)

var _ trcb.Conn = (*Conn)(nil)

type Conn struct {
	net.Conn
	rd      *bufio.Reader
	wr      *bufio.Writer
	meta    trcb.Meta
	slaveId byte
}

// GetMeta implements trcb.Conn.
func (c *Conn) GetMeta() trcb.Meta {
	return c.meta
}

func init() {
	// 注册 gs330 modbus 点位信息
	// 拆包器
	//c := NewLengthFieldBasedConn(&MockConn{data: data}, 2, 65535, 1, 2, 0, binary.BigEndian)
}

func NewConn(conn net.Conn, meta trcb.Meta) trcb.Conn {
	id, err := strconv.ParseInt(meta["id"], 16, 64)
	if err != nil {
		id = 0
	}
	return &Conn{
		Conn:    conn,
		rd:      bufio.NewReaderSize(conn, 4096),
		wr:      bufio.NewWriterSize(conn, 1024),
		meta:    meta,
		slaveId: byte(id),
	}
}

// Flush implements trcb.Conn.
func (c *Conn) Flush() error {
	return c.wr.Flush()
}

// Ping implements trcb.Conn.
func (c *Conn) Ping() error {
	// do noting
	return nil
}

// ReadFrame implements trcb.Conn.
func (c *Conn) ReadFrame() (trcb.Frame, error) {
	// 读取报文头
	head := make([]uint8, 3)
	_, err := io.ReadAtLeast(c.rd, head, 3)
	if err != nil {
		return nil, err
	}
	frameLen := head[2] + 2
	payload := make([]byte, frameLen)
	_, err = io.ReadFull(c.rd, payload)
	if err != nil {
		return nil, err
	}
	// CRC16 校验
	crc, expect := CRC16(append(head, payload[:len(payload)-2]...)), binary.LittleEndian.Uint16(payload[len(payload)-2:])
	if crc != expect {
		return nil, fmt.Errorf("modbus: response crc '%x' does not match expected '%x'", expect, crc)
	}
	// data := bytes2Uint16(payload)
	if head[1] == 0x03 {
		// resp := &trcb.Device{ID: "1", Name: c.meta["name"], Points: []trcb.Point{
		// 	{ID: "0", Name: "Ua", Value: float64(data[0]) * 0.01, Type: trcb.FLOAT64},
		// 	{ID: "1", Name: "Ub", Value: float64(data[1]) * 0.01, Type: trcb.FLOAT64},
		// 	{ID: "2", Name: "Uc", Value: float64(data[2]) * 0.01, Type: trcb.FLOAT64},
		// 	{ID: "3", Name: "Ia", Value: float64(data[3]) * 0.001, Type: trcb.FLOAT64},
		// 	{ID: "4", Name: "Ib", Value: float64(data[4]) * 0.001, Type: trcb.FLOAT64},
		// 	{ID: "5", Name: "Ic", Value: float64(data[5]) * 0.001, Type: trcb.FLOAT64},
		// 	{ID: "6", Name: "Fuab", Value: float64(data[6]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "7", Name: "Fuac", Value: float64(data[7]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "8", Name: "Fuia", Value: float64(data[8]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "9", Name: "Fuib", Value: float64(data[9]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "10", Name: "Fuic", Value: float64(data[10]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "11", Name: "Uas", Value: float64(data[11]) * 0.01, Type: trcb.FLOAT64},
		// 	{ID: "12", Name: "Ubs", Value: float64(data[12]) * 0.01, Type: trcb.FLOAT64},
		// 	{ID: "13", Name: "Ucs", Value: float64(data[13]) * 0.01, Type: trcb.FLOAT64},
		// 	{ID: "14", Name: "Ias", Value: float64(data[14]) * 0.001, Type: trcb.FLOAT64},
		// 	{ID: "15", Name: "Ibs", Value: float64(data[15]) * 0.001, Type: trcb.FLOAT64},
		// 	{ID: "16", Name: "Ics", Value: float64(data[16]) * 0.001, Type: trcb.FLOAT64},
		// 	{ID: "17", Name: "Fuabs", Value: float64(data[17]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "18", Name: "Fuacs", Value: float64(data[18]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "19", Name: "Fuias", Value: float64(data[19]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "20", Name: "Fuibs", Value: float64(data[20]) * 0.1, Type: trcb.FLOAT64},
		// 	{ID: "21", Name: "Fuics", Value: float64(data[21]) * 0.1, Type: trcb.FLOAT64},
		// }}
		// data, err := json.Marshal(resp)
		// if err != nil {
		// 	return trcb.LogicFrame{}, err
		// }
		// return trcb.LogicFrame{Cmd: trcb.Read, PayLoad: string(data)}, nil
	}

	return nil, nil
}
func (c *Conn) WriteFrame([]byte) error {

	// if lf.Cmd == trcb.Read {
	// 	if lf.PayLoad != "" {
	// 		// req := &trcb.Device{}
	// 		// err := json.Unmarshal([]byte(lf.PayLoad), &req)
	// 		// if err != nil {
	// 		// 	return err
	// 		// }
	// 	}
	// 	frame := &protocolFrame{make([]byte, 0, rtuAduMaxSize)}
	// 	aduRequest, err := frame.encodeRTUFrame(c.slaveId, ProtocolDataUnit{
	// 		FuncCode: FuncCodeReadHoldingRegisters,
	// 		Data:     uint162Bytes(0, 22),
	// 	})
	// 	if err != nil {
	// 		return err
	// 	}
	// 	_, err = c.wr.Write(aduRequest)
	// 	if err != nil {
	// 		return err
	// 	}
	// }

	// if lf.Cmd == trcb.Write {
	// 	//拼接写入响应

	// }

	return nil
}

// uint162Bytes creates a sequence of uint16 data.
func uint162Bytes(value ...uint16) []byte {
	data := make([]byte, 2*len(value))
	for i, v := range value {
		binary.BigEndian.PutUint16(data[i*2:], v)
	}
	return data
}

// bytes2Uint16 bytes convert to uint16 for register.
func bytes2Uint16(buf []byte) []uint16 {
	data := make([]uint16, 0, len(buf)/2)
	for i := 0; i < len(buf)/2; i++ {
		data = append(data, binary.BigEndian.Uint16(buf[i*2:]))
	}
	return data
}

// pduDataBlockSuffix creates a sequence of uint16 data and append the suffix plus its length.
func pduDataBlockSuffix(suffix []byte, value ...uint16) []byte {
	length := 2 * len(value)
	data := make([]byte, length+1+len(suffix))
	for i, v := range value {
		binary.BigEndian.PutUint16(data[i*2:], v)
	}
	data[length] = uint8(len(suffix))
	copy(data[length+1:], suffix)
	return data
}

// responseError response error.
func responseError(response ProtocolDataUnit) error {
	mbError := &ExceptionError{}
	if response.Data != nil && len(response.Data) > 0 {
		mbError.ExceptionCode = response.Data[0]
	}
	return mbError
}

// Exception Code
const (
	ExceptionCodeIllegalFunction                    = 1
	ExceptionCodeIllegalDataAddress                 = 2
	ExceptionCodeIllegalDataValue                   = 3
	ExceptionCodeServerDeviceFailure                = 4
	ExceptionCodeAcknowledge                        = 5
	ExceptionCodeServerDeviceBusy                   = 6
	ExceptionCodeNegativeAcknowledge                = 7
	ExceptionCodeMemoryParityError                  = 8
	ExceptionCodeGatewayPathUnavailable             = 10
	ExceptionCodeGatewayTargetDeviceFailedToRespond = 11
)

// ExceptionError implements error interface.
type ExceptionError struct {
	ExceptionCode byte
}

// Error converts known modbus exception code to error message.
func (e *ExceptionError) Error() string {
	var name string
	switch e.ExceptionCode {
	case ExceptionCodeIllegalFunction:
		name = "illegal function"
	case ExceptionCodeIllegalDataAddress:
		name = "illegal data address"
	case ExceptionCodeIllegalDataValue:
		name = "illegal data value"
	case ExceptionCodeServerDeviceFailure:
		name = "server device failure"
	case ExceptionCodeAcknowledge:
		name = "acknowledge"
	case ExceptionCodeServerDeviceBusy:
		name = "server device busy"
	case ExceptionCodeNegativeAcknowledge:
		name = "Negative Acknowledge"
	case ExceptionCodeMemoryParityError:
		name = "memory parity error"
	case ExceptionCodeGatewayPathUnavailable:
		name = "gateway path unavailable"
	case ExceptionCodeGatewayTargetDeviceFailedToRespond:
		name = "gateway target device failed to respond"
	default:
		name = "unknown"
	}
	return fmt.Sprintf("modbus: exception '%v' (%s)", e.ExceptionCode, name)
}

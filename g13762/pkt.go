package g13762

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"io"
	"reflect"
)

var order = binary.LittleEndian

type Packet interface {
	Decode(r io.Reader) error
	Encode(w io.Writer) error
}

// 通讯方式
type Mc byte

type AFN uint8

const (
	_ Mc = iota
	// 集中式电力载波
	CentralizedRoutingCarrierCommunication
	// 分布式电力载波
	DistributedRoutingCarrierCommunication
	HPLC
	_
	_
	_
	_
	_
	_
	// 微波无线通信
	MicropowerWirelessCommunication
	_
	_
	_
	_
	_
	_
	_
	_
	_
	// 以太网通讯
	NET
	// 其他都是未定义
)
const (
	ConfirmDenial AFN = iota
	Initialize
	DataForwarding
	Query
	Test
	Control
	Report
	_
	_
	_
	_
	_
	_
	_
	_
	_
	RoutingQuery
	RoutingSettings
	RoutingControl
	RouteDataForward
	RouteDataReading
	// 文件传输
	FileTransfer
	InternalDebugging      = 0xF0
	ConcurrentMeterReading = 0xF1
)

var afnmap = map[AFN]string{
	ConfirmDenial:          "ConfirmDenial",
	Initialize:             "Initialize",
	DataForwarding:         "DataForwarding",
	Query:                  "Query",
	Test:                   "Test",
	Control:                "Control",
	Report:                 "Report",
	RoutingQuery:           "RoutingQuery",
	RoutingSettings:        "RoutingSettings",
	RoutingControl:         "RoutingControl",
	RouteDataForward:       "RouteDataForward",
	RouteDataReading:       "RouteDataReading",
	FileTransfer:           "FileTransfer",
	InternalDebugging:      "InternalDebugging",
	ConcurrentMeterReading: "ConcurrentMeterReading",
}

func (a AFN) String() string {
	if des, ok := afnmap[a]; ok {
		return des
	} else {
		return "unkown"
	}
}

// 注册解码器
func init() {
	RegisterDecoder(0x00, decodeAF00)
	// * 01报文返回的都是确认和未确认的报文 不需要解码
	// RegisterDecoder(0x01, decodeAF01)
	RegisterDecoder(0x02, decodeAF02)
	RegisterDecoder(0x02, decodeAF03)
	RegisterDecoder(0x14, decodeAF14)
	RegisterDecoder(0x03, decodeAF03)
	RegisterDecoder(0x13, decodeAF13)
	RegisterDecoder(0x10, decodeAF10)
}

// 反序列化 注意这的Frame 并不会封包
func Marshal(p Packet) []byte {
	buf := new(bytes.Buffer)
	err := p.Encode(buf)
	if err != nil {
		println(err.Error())
	}
	return buf.Bytes()
}

// 封包器 请确保进入的是完整的包
func Pack(payload []byte) []byte {
	head := []byte{0x68}
	// 写入报文长度 包含 1 个长度的魔数头 2 个长度的报文长度 1 个字节的校验码 1 个字节的结束符
	// 2+1+1+1 = 5
	headLen := make([]byte, 2)
	binary.LittleEndian.PutUint16(headLen, uint16(len(payload)+5))
	// 对 content 计算 cs
	head = append(head, headLen...)
	var cs = uint8(0)
	for _, v := range payload {
		cs += v
	}
	frame := append(head, payload...)
	frame = append(frame, cs, 0x16)
	return frame
}
func Unmarshal(src []byte, v Packet) error {
	buf := bytes.NewBuffer(src)
	rv := reflect.ValueOf(v)
	// 需要判断一下 是否为指针类型 如果不是的话 就报错
	if rv.Kind() != reflect.Ptr || rv.IsNil() {
		return &InvalidUnmarshalError{reflect.TypeOf(v)}
	}

	return v.Decode(buf)
}

type InvalidUnmarshalError struct {
	Type reflect.Type
}

func (e *InvalidUnmarshalError) Error() string {
	if e.Type == nil {
		return "json: Unmarshal(nil)"
	}

	if e.Type.Kind() != reflect.Ptr {
		return "json: Unmarshal(non-pointer " + e.Type.String() + ")"
	}
	return "json: Unmarshal(nil " + e.Type.String() + ")"
}

type Creater func() (int, Packet)

// 数组反转
func Reverse(list []byte) []byte {
	// 转成切片 防止传入定长数组导致值修改失败
	data := list[:]
	for i, j := 0, len(data)-1; i < j; i, j = i+1, j-1 {
		data[i], data[j] = data[j], data[i]
	}
	return data
}
func ReverseHex(hexdata string) ([]byte, error) {
	data, err := hex.DecodeString(hexdata)
	if err != nil {
		return nil, err
	}
	return Reverse(data), nil
}

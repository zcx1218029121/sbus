package g698

import (
	"bytes"
	"encoding/binary"
	"sync"
	"time"
	"trcb/g698/choice"
	"trcb/g698/data"
	"trcb/g698/util"

	"github.com/howeyc/crc16"
)

//Frame 的抽象和Frame 的构造工厂
const (
	Start = 0x68
	End   = 0x16
)

//基本数据类型 698 to go 转换

type Frame struct {

	//start   byte 交给拆包器校验
	len           int
	control       Control
	Address       Address
	hcs           uint16
	framingWapper FramingWapper
	fcs           uint16
	//end     byte
}

func (sf Frame) GetPackLen() int {
	return sf.len
}
func (sf Frame) GetControl() Control {
	return sf.control
}
func (sf Frame) GetAddress() Address {
	return sf.Address
}
func (sf Frame) GetApdu() Apdu {
	return sf.framingWapper.Apdu
}

func (sf Frame) GetFramingWapper() data.Info {
	return sf.framingWapper
}

func (sf Frame) GetLen() int {

	return 2 + sf.control.GetLen() + sf.Address.GetLen() + 2 + sf.framingWapper.GetLen() + 2

}

func (sf *Frame) Encode(buffer *bytes.Buffer) error {
	payload := bytes.NewBuffer(make([]byte, 0))
	body := bytes.NewBuffer(make([]byte, 0))
	_ = sf.framingWapper.Encode(body)
	head := bytes.NewBuffer(make([]byte, 0))
	_ = NewLen(len(body.Bytes())+7+sf.Address.GetLen(), false).Encode(head)
	_ = sf.control.Encode(head)
	_ = sf.Address.Encode(head)
	hcs := crc16.Checksum(head.Bytes(), crc16.CCITTTable)
	payload.Write(head.Bytes())
	_ = binary.Write(payload, binary.LittleEndian, hcs)
	payload.Write(body.Bytes())

	//  校验全部 Frame
	fcs := crc16.Checksum(payload.Bytes(), crc16.CCITTTable)
	_ = binary.Write(payload, binary.LittleEndian, fcs)
	_, err := buffer.Write(payload.Bytes())
	if err != nil {
		return err
	}
	return nil
}

//DecodeFrame Frame解析
func DecodeFrame(buffer *bytes.Buffer) (*Frame, error) {
	var err error
	frame := &Frame{}

	c, err := DecodeControl(buffer)
	if err != nil {
		return nil, err
	}

	a, err := DecodeAddress(buffer)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &frame.hcs)
	if err != nil {
		return nil, err
	}
	// 分帧传输
	apdu, err := DecodeFramingWapper(buffer, *c)
	if err != nil {
		return nil, err
	}
	{
		frame.len = buffer.Len()
		frame.control = *c
		frame.Address = *a
		frame.framingWapper = *apdu
	}
	err = util.Read(buffer, &frame.fcs)
	if err != nil {
		return nil, err
	}
	return frame, nil

}

type Framing struct {
	Data uint16
	mu   sync.Mutex
}

func (sf *Framing) GetFrameType() uint16 {
	return sf.Data >> 13
}
func (sf *Framing) GetSeq() uint16 {
	return sf.Data & 4095
}

//SeqInc add seq
func (sf *Framing) SeqInc() {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	newSeq := sf.GetSeq() + 1
	if newSeq > 4095 {
		newSeq = 0
	}
	SetStateUin16(&sf.Data, newSeq)
}
func (sf *Framing) GetLen() int {
	return 2
}
func (sf *Framing) Encode(buffer *bytes.Buffer) error {
	return util.Write(buffer, sf.Data)
}
func DecodeFraming(buffer *bytes.Buffer) (*Framing, error) {
	var err error
	framing := &Framing{}
	err = util.Read(buffer, &framing.Data)
	if err != nil {
		return nil, err
	}

	return framing, nil
}
func SetStateUin16(des *uint16, state uint16) {
	*des = *des | state
}
func IsStateUin16(des uint16, i uint16) bool {
	return des&(1<<i) > 0
}
func SetStateUin8(des *uint8, state uint8) {
	*des = *des | state
}
func IsStateUin8(des uint8, i int) bool {
	return (des & (0x01 << i)) != 0
}

// =================== Frame 工厂 ===================================

func NewFrame(c Control, address Address, framingWapper FramingWapper) *Frame {
	return &Frame{control: c, Address: address, framingWapper: framingWapper}
}

func LinkResponseFrame(c Control, address Address, PIID data.PIID, requestTime data.DateTime, recvTime data.DateTime, ResponseTime data.DateTime) *Frame {
	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: LinkApdu{Choice: choice.LinkResponse,
			Data: NewLinkResponse(PIID, requestTime, recvTime, ResponseTime)}})
}

// ProxyTransCommandRequest 发送代理请求
func ProxyTransCommandRequest(c Control, address Address, PIID data.PIID, OAD data.OAD, comdcb data.COMDCB, UsRevTimeout data.LongUnsigned, UsByteTimeout data.LongUnsigned, AucCmd *data.OctetString) *Frame {
	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: ClientApdu{Choice: choice.ProxyRequest,
			Data: &data.ProxyRequest{Choice: choice.ProxyTransCommandRequest,
				Data: data.NewProxyTransCommandRequest(PIID, OAD, comdcb, UsRevTimeout, UsByteTimeout, AucCmd)}}})
}

// LinkRequestFrame 发送LinkRequset
func LinkRequestFrame(c Control, address Address) *Frame {
	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: LinkApdu{Choice: choice.LinkRequest,
			Data: NewLinkRequest(0, time.Now(), 20)}})
}

// ConnRequestFrame 发送连接请求
func ConnRequestFrame(c Control, address Address, PIIDACD data.PIIDACD) *Frame {
	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: ClientApdu{Choice: choice.ConnectRequest,
			Data: ConnectRequest{
				PIIDACD:              PIIDACD,
				ConnectMechanismInfo: 0,
				AppConnectionInfo: AppConnectionInfo{
					ProtocolVersion:     20,
					ProtocolConformance: *data.NewBitStringFixLen([]byte{0, 0, 0, 0, 0, 0, 0, 0}),
					FunctionConformance: *data.NewBitStringFixLen([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}),
					MaxSendPerFrame:     4396,
					MaxReceivePerFrame:  4396,
					MaxFrameNum:         10,
					MaxApduSize:         4396,
					ConnectionTimeout:   4396},
			},
			TimeTag: *data.NewOptional(nil),
		},
	})

}

func ReportResponseList(c Control, address Address, list data.ReportResponseList) *Frame {

	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: ClientApdu{Choice: choice.ReportResponse,
			Data: &data.ReportResponse{
				Choice: choice.ReportResponseList,
				Data:   list,
			},
			TimeTag: *data.NewOptional(nil),
		},
	})
}
func ReportResponseRecordList(c Control, address Address, list data.ReportResponseList) *Frame {

	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: ClientApdu{Choice: choice.ReportResponse,
			Data: &data.ReportResponse{
				Choice: choice.ReportResponseRecordList,
				Data:   &list,
			},
			TimeTag: *data.NewOptional(nil),
		},
	})
}
func ReportResponseTransData(c Control, address Address, piid ...data.PIID) *Frame {
	seq := data.NewSequence(nil)
	for _, d := range piid {
		seq.AddItem(data.PiIdData{PIID: d})
	}

	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: ClientApdu{Choice: choice.ReportResponse,
			Data: &data.ReportResponse{
				Choice: choice.ReportResponseTransData,
				Data:   &data.ReportResponseTransData{Sequence: *seq},
			},
			TimeTag: *data.NewOptional(nil),
		},
	})
}
func GetRequestNormal(c Control, address Address, piid data.PIID, oad data.OAD) *Frame {

	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: ClientApdu{Choice: choice.GetRequest,
			Data: &data.GetRequest{
				Choice: choice.GetRequestNormal,
				Data:   &data.GetRequestNormal{PIID: piid, OAD: oad},
			},
			TimeTag: *data.NewOptional(nil),
		},
	})
}
func GetRequestNormalList(c Control, address Address, piid data.PIID, oads ...data.OAD) *Frame {

	seq := &data.Sequence{HasSize: true}
	for _, oad := range oads {
		seq.AddItem(oad)
	}
	return NewFrame(c, address, FramingWapper{Framing: nil,
		Apdu: ClientApdu{Choice: choice.GetRequest,
			Data: &data.GetRequest{
				Choice: choice.GetRequestNormalList,
				Data:   &data.GetRequestNormalList{PIID: piid, Sequence: *seq},
			},
			TimeTag: *data.NewOptional(nil),
		},
	})
}

//func ProxyTransCommandRequest(c Control, address Address, piid data.PIID, oads ...data.OAD) *Frame {
//
//	return NewFrame(c, address, FramingWapper{Framing: nil,
//		Apdu: ClientApdu{Choice: choice.GetRequest,
//			Data: &data.GetRequest{
//				Choice: choice.GetRequestNormal,
//				Data:   &data.GetRequestNormal{PIID: piid, OAD: oad},
//			},
//			TimeTag: *data.NewOptional(nil),
//		},
//	})
//}

//ConnectResponseFrame 构建响应
func ConnectResponseFrame(c Control, address Address, piidacd data.PIIDACD, version data.FactoryVersion, info AppConnectionInfo, connectResponseInfo data.ConnectResponseInfo) *Frame {
	return NewFrame(c, address, FramingWapper{Framing: nil, Apdu: ServerApdu{Choice: choice.ConnectResponse,
		Data: ConnectResponse{
			PIIDACD:             piidacd,
			FactoryVersion:      version,
			AppConnectionInfo:   info,
			ConnectResponseInfo: connectResponseInfo,
		},
	}})
}

func Encode(info data.Info) ([]byte, error) {
	send := bytes.NewBuffer(make([]byte, 0))

	err := info.Encode(send)
	if err != nil {
		return nil, err
	}
	return send.Bytes(), nil
}

// func EncodeAndAsyncWrite(c gnet.Conn, info data.Info) error {
// 	send, err := Encode(info)
// 	if err != nil {
// 		return err
// 	}
// 	return c.AsyncWrite(send)
// }

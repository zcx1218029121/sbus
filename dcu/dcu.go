package dcu

import (
	"bytes"
	"encoding/binary"
	"io"
	"log"
)

var MAGIC uint32 = 0x47_41_45_41
var _ Packet = (*DcuPacket)(nil)
var createrRegistry = make(map[AsduType]AsduCreator, 0)

type AsduCreator func() Asdu

func RegisterInit(asduType AsduType, fun AsduCreator) {
	createrRegistry[asduType] = fun
}

// 注册解码器
func init() {
	RegisterInit(MeasurementData, func() Asdu {
		return &MeasurementDataAsdu{}
	})
	RegisterInit(HisCommand, func() Asdu {
		return &HitCommandAsdu{}
	})

}

type Cot byte
type AsduType byte

const (
	// 指在通讯连接重连后对数据的主动发送MeasurementData
	BackgroundToSend Cot = 0x02
	// 指由DCU主动上送的突发信号
	Sudden Cot = 0x03
	// 主站向DCU召测，及DCU相应召测
	ReqOrResp Cot = 0x05
	//主站下发命令
	Active Cot = 0x06
	//DCU收到命令时应答主站
	ActiveAck Cot = 0x07
	//DCU完成命令时应答主站 可选
	ActiveStop Cot = 0x08
)

const (
	HisCommand             AsduType = 0x02
	MeasurementData        AsduType = 0x11
	MeasurementDataT       AsduType = 0x12
	WorkingConditionMeter  AsduType = 0x13
	WorkingConditionMeterT AsduType = 0x14
)

// Tcp Frame --> [opcode][frame] ([gaea][payloadLen][content])
// DcuPacket 佳和dcu协议解析包
type DcuPacket struct {
	Control Control
	Seq     byte
	DcuId   uint32
	Asdu    Asdu
}

func (p *DcuPacket) SetControl(control Control) {
	p.Control = control
}
func (p *DcuPacket) GetControl() Control {
	return p.Control
}

type Asdu interface {
	Packet
	GetType() AsduType
	GetCot() Cot
	SetType(asduType AsduType)
}

// Decode implements Packet
func (p *DcuPacket) Decode(r io.Reader) error {
	control := &Control{}
	err := control.Decode(r)
	if err != nil {
		return err
	}
	p.Control = *control

	seq, err := ReadUint8(r)
	if err != nil {
		return err
	}
	p.Seq = seq

	id, err := ReadUint32LE(r)
	if err != nil {
		return err
	}
	p.DcuId = id
	if p.Control.IsState(CFrameLink) {
		return nil
	}
	var asduType AsduType

	err = binary.Read(r, binary.LittleEndian, &asduType)
	if err != nil {
		return err
	}

	asdu := createrRegistry[asduType]()
	asdu.SetType(asduType)
	err = asdu.Decode(r)
	if err != nil {
		return err
	}
	p.Asdu = asdu
	return err
}

// Encode implements Packet
func (p *DcuPacket) Encode(w io.Writer) error {
	if p.Asdu == nil {
		err := p.WriteHaed(w)
		return err
	}
	err := p.WriteHaed(w)
	if err != nil {
		return err
	}
	err = p.Asdu.Encode(w)
	return err
}
func (p *DcuPacket) WriteHaed(w io.Writer) error {
	//write Control
	err := p.Control.Encode(w)
	if err != nil {
		return err
	}
	//write Seq
	err = WriteUint8(w, p.Seq)
	if err != nil {
		return err
	}
	//DcuId
	err = WriteUint32LE(w, p.DcuId)
	if err != nil {
		return err
	}
	return nil
}
func Ping(id uint32) *DcuPacket {
	return &DcuPacket{
		Control: *NewLinkControl(false, false),
		Seq:     0,
		DcuId:   id,
	}

}
func Pong(id uint32) *DcuPacket {
	return &DcuPacket{
		Control: *NewLinkControl(false, true),
		Seq:     0,
		DcuId:   id,
	}
}

// send data frame
func NewDataFrame(needAck bool, cmd bool, asdu Asdu, id uint32) *DcuPacket {
	return &DcuPacket{
		Control: *NewDataControl(needAck, cmd),
		Asdu:    asdu,
		Seq:     0,
		DcuId:   id,
	}
}

// send frame with seq
func NewDataFrameWithSeq(needAck bool, cmd bool, asdu Asdu, id uint32) *DcuPacket {
	return &DcuPacket{
		Control: *NewDataControl(needAck, cmd),
		Asdu:    asdu,
		Seq:     byte(Seq.NextUint8()),
		DcuId:   id,
	}
}

func NewMeterFramePkt(ack bool, cmd bool, id uint32, cot Cot, meter []Meter) *DcuPacket {
	return NewDataFrameWithSeq(ack, cmd, NewMeasurementDataAsdu(cot, meter...), id)
}

// Marshal 并不会写入魔数 和报文长度
func Marshal(p DcuPacket) []byte {
	buf := new(bytes.Buffer)
	err := p.Encode(buf)
	if err != nil {
		log.Println(err)
	}
	return buf.Bytes()
}
func MarshalFrame(p DcuPacket) []byte {
	buf := new(bytes.Buffer)
	payload := Marshal(p)
	binary.Write(buf, binary.LittleEndian, MAGIC)
	binary.Write(buf, binary.LittleEndian, uint16(len(payload)))
	buf.Write(payload)
	return buf.Bytes()
}
func Unmarshal(data []byte, pkt *DcuPacket) error {
	bf := bytes.NewBuffer(data)
	err := pkt.Decode(bf)
	if err != nil {
		return err
	}
	return nil
}
func Read(r io.Reader) (*DcuPacket, error) {
	packet := &DcuPacket{}
	err := packet.Decode(r)
	if err != nil {
		return nil, err
	}
	return packet, nil
}

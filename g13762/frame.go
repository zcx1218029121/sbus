package g13762

import (
	"encoding/binary"
	"io"
)

type Decoder func(fn int, r io.Reader) (Packet, error)

var decoderMapper map[AFN]Decoder = make(map[AFN]Decoder)

func RegisterDecoder(afn AFN, d Decoder) {
	decoderMapper[afn] = d
}

var _ Packet = (*Frame)(nil)
var _ Packet = (*InformationDomain)(nil)

// 1376.2 协议的基本frame 包
// ! 以下所有的位状态 都是用true 表示1 false 表示0
type Frame struct {
	control           uint8
	InformationDomain InformationDomain
	A1                [6]byte
	A2                []byte
	A3                [6]byte
	AFN               AFN
	DT                DT
	// 用户数据单元
	Content Packet
}

// DIR=0：flase 表示此帧报文是由集中器发出的下行报文；
// DIR=1： true 表示此帧报文是由通信模块发出的上行报文。
func (f *Frame) DIR() bool {
	return IsState(f.control, 7)
}

// PRM = 0 表示此帧报文来自从动站
// PRM = 1 表示此帧报文来自启动站
func (f *Frame) PRM() bool {
	return IsState(f.control, 6)
}

// 通讯方式 详解 pkt.go
func (f *Frame) Mc() Mc {
	return Mc(f.control << 2 >> 2)
}

// Decode implements Packet
func (f *Frame) Decode(r io.Reader) error {
	err := binary.Read(r, order, &f.control)
	if err != nil {
		return err
	}
	err = f.InformationDomain.Decode(r)
	if err != nil {
		return err
	}

	// 如果是主节点下发的话需要解析 A2 A2的长度为中继级别*6
	// 如果 通信模块标识存在表示 表示是对附加节点的操作不存在 Address
	if f.InformationDomain.SalveModule() {
		err = binary.Read(r, order, &f.A1)
		if err != nil {
			return err
		}
		size := f.InformationDomain.RelayLevel() * 6
		f.A2 = make([]byte, size)
		err = binary.Read(r, order, &f.A2)
		if err != nil {
			return err
		}
		// 解析A3 如果是广播地址的话A3为999 999 999 999H 则表示广播地址
		err = binary.Read(r, order, &f.A3)
		if err != nil {
			return err
		}
	}

	// 读取AFn
	err = binary.Read(r, order, &f.AFN)
	if err != nil {
		return err
	}

	dt := &dt{}
	err = dt.Decode(r)
	if err != nil {
		return err
	}
	f.DT = dt
	if deocder, ok := decoderMapper[f.AFN]; ok {
		f.Content, err = deocder(f.DT.GetFn(), r)
		if err != nil {
			return err
		}
	}
	// cs 交给拆包器校验
	return nil
}

// Encode implements Packet
func (f *Frame) Encode(w io.Writer) error {
	err := binary.Write(w, order, &f.control)
	if err != nil {
		return err
	}
	err = f.InformationDomain.Encode(w)
	if err != nil {
		return err
	}

	// 如果是主节点下发的话需要解析 A2 A2的长度为中继级别*6
	if f.InformationDomain.SalveModule() {
		err = binary.Write(w, order, &f.A1)
		if err != nil {
			return err
		}
		size := f.InformationDomain.RelayLevel() * 6
		f.A2 = make([]byte, size)
		err = binary.Write(w, order, &f.A2)
		if err != nil {
			return err
		}
		err = binary.Write(w, order, &f.A3)
		if err != nil {
			return err
		}
	}
	// 读取A
	err = binary.Write(w, order, &f.AFN)
	if err != nil {
		return err
	}

	err = f.DT.Encode(w)
	if err != nil {
		return err
	}
	if f.Content != nil {
		err = f.Content.Encode(w)
		if err != nil {
			return err
		}
	}

	return nil
}

// 设备信息域名
type InformationDomain struct {
	BS1 uint8
	BS2 uint8
	// 预计应答字节数
	RecByteSize uint8
	BS3         uint16
	Seq         uint8
}

type InformationDomainOption func(*InformationDomain)

// 路由标识
func Routing() InformationDomainOption {
	return func(id *InformationDomain) {
		id.BS1 = id.BS1 | 1
	}
}

// 附属节点
func SubNode() InformationDomainOption {
	return func(info *InformationDomain) {
		info.BS1 = info.BS1 | 1<<1
	}
}

// 对子节点的控制
func SalveModule() InformationDomainOption {
	return func(info *InformationDomain) {
		info.BS1 = info.BS1 | 1<<2
	}
}

func ConflictDetection() InformationDomainOption {
	return func(info *InformationDomain) {
		info.BS1 = info.BS1 | 1<<3
	}
}

// 信道标识
func Channel(channel uint8) InformationDomainOption {
	// 信道范围为 0-15
	if channel > 15 {
		channel = 0
	}
	return func(info *InformationDomain) {
		info.BS2 = info.BS2 | channel
	}
}

func ErrorCorrectionCoding(errCode uint8) InformationDomainOption {
	// 信道范围为 0-15
	if errCode > 15 {
		errCode = 0
	}
	return func(info *InformationDomain) {
		info.BS2 = info.BS2 | errCode<<4
	}
}

// 预计收到数据
func RecByteSize(RecByteSize uint8) InformationDomainOption {
	return func(info *InformationDomain) {
		info.RecByteSize = RecByteSize
	}
}

func Rate(rate uint64) InformationDomainOption {

	return func(info *InformationDomain) {
		//这个值不会大于127
		if rate >= 127 {
			info.BS3 = info.BS3 | (1 << 15)
			// 如果速率为千 Rate
			info.BS3 = info.BS3 | uint16(rate/1000)
		}
		info.BS3 = info.BS3 | uint16(rate)

	}
}

// 构建消息体
func NewInformationDomain(opts ...InformationDomainOption) InformationDomain {
	info := &InformationDomain{Seq: Seq.Next()}
	for _, opt := range opts {
		opt(info)
	}
	
	return *info
}

func (info *InformationDomain) Routing() bool {

	return IsState(info.BS1, 0)
}
func (info *InformationDomain) SubNode() bool {
	return IsState(info.BS1, 1)
}
func (info *InformationDomain) SalveModule() bool {
	return IsState(info.BS1, 2)
}
func (info *InformationDomain) ConflictDetection() bool {
	return IsState(info.BS1, 3)
}

// 中继级别
func (info *InformationDomain) RelayLevel() uint8 {
	return info.BS1 >> 4
}

// 纠错码
func (info *InformationDomain) ErrorCorrectionCoding() uint8 {
	return info.BS2 >> 4
}

// 获取信道标识
func (info *InformationDomain) Channel() uint8 {
	return info.BS2 << 4 >> 4
}
func (info *InformationDomain) Rate() uint64 {
	if IsState16(info.BS3, 15) {
		return uint64(info.BS3<<1) * 1000
	} else {
		return uint64(info.BS3)
	}
}

// Decode implements Packet
func (info *InformationDomain) Decode(r io.Reader) error {
	err := binary.Read(r, order, &info.BS1)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &info.BS2)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &info.RecByteSize)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &info.BS3)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &info.Seq)
	if err != nil {
		return err
	}
	return nil
}

// Encode implements Packet
func (info *InformationDomain) Encode(w io.Writer) error {
	err := binary.Write(w, order, &info.BS1)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &info.BS2)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &info.RecByteSize)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &info.BS3)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &info.Seq)
	if err != nil {
		return err
	}
	return nil
}
func IsState(des byte, i uint16) bool {
	return des&(1<<i) > 0
}
func IsState16(des uint16, i uint16) bool {
	return des&(1<<i) > 0
}
func IsState32(des uint32, i int) bool {
	return des&(1<<i) > 0
}

type NewContent func(int, Packet)

func NewFrame(dir bool, PRM bool, Mc Mc, AFN AFN, fn uint8, InformationDomain InformationDomain, content Packet) *Frame {
	var control uint8 = 0
	if dir {
		control = control | 0b10_00_00_00
	}
	if PRM {
		control = control | 0b01_00_00_00
	}
	control = control | uint8(Mc)

	return &Frame{
		control:           control,
		AFN:               AFN,
		InformationDomain: InformationDomain,
		DT:                NewDt(fn),
		Content:           content,
	}
}

// * 构建 通过HPLC 终端下发到集中器的报文
func NewHPLCReqFrame(AFN AFN, fn uint8, InformationDomain InformationDomain, content Packet) *Frame {
	return NewFrame(false, true, HPLC, AFN, fn, InformationDomain, content)
}

// * 构建 通过HPLC 终端下发到集中器的报文 这里传入一个闭包
func NewHPLCReqFrameWithCreater(afn AFN, InformationDomain InformationDomain, creater func() Creater) *Frame {
	fn, pkt := creater()()
	return NewHPLCReqFrame(afn, uint8(fn), InformationDomain, pkt)
}

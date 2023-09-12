package g13762

import (
	"encoding/binary"
	"io"
)

var _ Packet = (*ListenForInformationFromTheNodeReq)(nil)
var _ Packet = (*MasterNodeAddressResp)(nil)

// AFN 03 的数据类型
// F1：厂商代码和版本信息 无数据单元
// F2：噪声值 无数据单元
// F3: 从节点侦听信息数据单元  start 开始节点地址 size 读取节点的数量
func NewListenForInformationFromTheNodeReq(start uint8, size uint8) (int, Packet) {
	return 3, &ListenForInformationFromTheNodeReq{
		Start: start,
		Size:  size,
	}
}

// F4: 查询主节点地址 无数据单元
// F5: 主节点状态字和通信速率 无数据单元
// F6 :主节点干扰状态 无数据单元
// F7 :读取从节点监控最大超时时间 无数据单元
// F8 查询无线通信参数  无数据单元
// F9：通信延时相关广播通信时长

type ListenForInformationFromTheNodeReq struct {
	Start uint8
	Size  uint8
}

// Decode implements Packet
func (l *ListenForInformationFromTheNodeReq) Decode(r io.Reader) error {
	return binary.Read(r, order, l)

}

// Encode implements Packet
func (l *ListenForInformationFromTheNodeReq) Encode(w io.Writer) error {
	return binary.Write(w, order, l)
}

// 主节点干扰状态
type MainInterferenceStateReq struct {
	// 持续时间
	Duration byte
}

func (m *MainInterferenceStateReq) Decode(r io.Reader) error {
	return binary.Read(r, binary.BigEndian, &m.Duration)
}

// Encode implements Packet
func (m *MainInterferenceStateReq) Encode(w io.Writer) error {
	return binary.Write(w, binary.BigEndian, &m.Duration)
}

type MasterNodeAddressResp struct {
	address [6]uint8
}

// Decode implements Packet
func (m *MasterNodeAddressResp) Decode(r io.Reader) error {
	return binary.Read(r, binary.BigEndian, &m.address)
}

// Encode implements Packet
func (m *MasterNodeAddressResp) Encode(w io.Writer) error {
	return binary.Write(w, binary.BigEndian, &m.address)
}

func (m *MasterNodeAddressResp) GetAddress() uint64 {
	return toUint(Reverse(m.address[:]), 6)
}
func (m *MasterNodeAddressResp) GetAddressData() [6]byte {
	return m.address
}
func decodeAF03(fn int, r io.Reader) (Packet, error) {
	if fn == 4 {
		p := &MasterNodeAddressResp{}
		err := p.Decode(r)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	return nil, nil
}

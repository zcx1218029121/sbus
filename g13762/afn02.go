package g13762

import (
	"encoding/binary"
	"io"
)

type ProtocolType uint8

// 国标抄表协议类型
const (
	// DL/T 645—1997
	DLT645_1997 ProtocolType = iota + 1
	//DL/T 645—2007
	DLT645_2007
	// DLT 698.45
	DLT698_45
)

// 上行报文和下行的报文的类型是一样的
var _ Packet = (*ForwardCommunication)(nil)

// afn 0x02 数据转发的报文
// f1 只有一个 为了统一解码 依然提供decode 方法
type ForwardCommunication struct {
	ProtocolType ProtocolType
	// 透传报文的长度
	len uint8
	// 报文正文
	Content []byte
}

// Decode implements Packet
func (f *ForwardCommunication) Decode(r io.Reader) error {
	// 获取透传报文的类型
	err := binary.Read(r, order, &f.ProtocolType)
	if err != nil {
		return err
	}
	// 获取透传的的报文长度
	err = binary.Read(r, order, &f.len)
	if err != nil {
		return err
	}
	// 获取透传报文 content
	f.Content = make([]byte, f.len)
	err = binary.Read(r, order, &f.Content)
	if err != nil {
		return err
	}
	return err
}

// Encode implements Packet
func (f *ForwardCommunication) Encode(w io.Writer) error {
	err := binary.Write(w, order, &f.ProtocolType)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, uint8(len(f.Content)))
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &f.Content)
	if err != nil {
		return err
	}
	return nil
}

// 解码AF00 的相关报文
func decodeAF02(fn int, r io.Reader) (Packet, error) {
	p := &ForwardCommunication{}
	err := p.Decode(r)
	if err != nil {
		return nil, err
	}
	return p, err
}

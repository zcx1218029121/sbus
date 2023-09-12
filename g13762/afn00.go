package g13762

import (
	"encoding/binary"
	"io"
)

var _ Packet = (*Confirm)(nil)
var _ Packet = (*Deny)(nil)

// AFN00 确认否认报文数据单元
type Confirm struct {
	// 状态字
	bs uint32
	//等待超时时间
	timeout uint16
}

// 获取 状态字 1为true  0 为false
// index 0 为命令状态 true 为已处理 0为未处理
// index 1-31 为通道状态  true 为忙 false 为闲
func (c *Confirm) GetState() []bool {
	result := make([]bool, 0)
	for i := 0; i < 32; i++ {
		result = append(result, IsState32(c.bs, i))
	}
	return result
}

// Decode implements Packet
func (c *Confirm) Decode(r io.Reader) error {
	err := binary.Read(r, binary.BigEndian, &c.bs)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &c.timeout)
	if err != nil {
		return err
	}
	return nil

}

// Encode implements Packet
func (c *Confirm) Encode(w io.Writer) error {
	err := binary.Write(w, binary.BigEndian, &c.bs)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &c.timeout)
	if err != nil {
		return err
	}
	return nil
}

//AFN00
type Deny struct {
	ErrCode uint8
}

// Decode implements Packet
func (d *Deny) Decode(r io.Reader) error {
	err := binary.Read(r, order, d.ErrCode)
	if err != nil {
		return err
	}
	return nil
}

// Encode implements Packet
func (d *Deny) Encode(w io.Writer) error {
	err := binary.Write(w, order, d.ErrCode)
	if err != nil {
		return err
	}
	return nil
}

// 解码AF00 的相关报文
func decodeAF00(fn int, r io.Reader) (Packet, error) {
	var p Packet
	if fn == 1 {
		p = &Confirm{}
	} else {
		p = &Deny{}
	}
	err := p.Decode(r)
	if err != nil {
		return nil, err
	}
	return p, nil
}

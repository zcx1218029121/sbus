package g13762

import (
	"encoding/binary"
	"io"
)

var _ Packet = (*RoutReadResp)(nil)
var _ Packet = (*RoutReadReq)(nil)

/**
* ! resp 指报文上行
* ! req 指报文下行
**/
func NewRoutReadResp() (int, Packet) {
	return 1, &RoutReadResp{
		Tag:     2,
		CommTag: 0,
		Content: []byte{1, 2, 3},
	}
}

//AFN 14 路由数据抄读类
type RoutReadReq struct {
	// 通讯相位
	Phase uint8
	//从节点地址
	SubAddress [6]byte
	//从节点序号
	SubIndex uint16
}

// Decode implements Packet
func (req *RoutReadReq) Decode(r io.Reader) error {
	err := binary.Read(r, order, &req.Phase)
	if err != nil {
		return err
	}
	err = binary.Read(r, binary.BigEndian, &req.SubAddress)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &req.SubIndex)
	return err
}

// Encode implements Packet
func (req *RoutReadReq) Encode(w io.Writer) error {
	err := binary.Write(w, order, &req.Phase)
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.BigEndian, &req.SubAddress)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &req.SubIndex)
	return err
}
// 路由抄读响应
type RoutReadResp struct {
	// 抄读标志
	Tag uint8
	// 通信延时相关性标志
	CommTag uint8
	//路由请求数据长度 L
	len uint8
	// 路由抄读报文响应
	Content []byte
	// 附属节点数量
	SubSize uint8
	//附属节点地址
	SubAddress [][6]byte
}
// Decode implements Packet
func (resp *RoutReadResp) Decode(r io.Reader) error {
	err := binary.Read(r, order, &resp.Tag)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &resp.CommTag)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &resp.len)
	if err != nil {
		return err
	}
	resp.Content = make([]byte, resp.len)
	err = binary.Read(r, order, &resp.Content)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &resp.SubSize)
	if err != nil {
		return err
	}
	resp.SubAddress = make([][6]byte, 0)
	for i := 0; i < int(resp.SubSize); i++ {
		var subAddress [6]byte
		err := binary.Read(r, order, &subAddress)
		if err != nil {
			return err
		}
		resp.SubAddress = append(resp.SubAddress, subAddress)
	}
	return nil

}

// Encode implements Packet
func (resp *RoutReadResp) Encode(w io.Writer) error {
	err := binary.Write(w, order, &resp.Tag)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &resp.CommTag)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, uint8(len(resp.Content)))
	if err != nil {
		return err
	}

	err = binary.Write(w, order, &resp.Content)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &resp.SubSize)
	if err != nil {
		return err
	}
	for _, v := range resp.SubAddress {
		err := binary.Write(w, order, v)
		if err != nil {
			return err
		}
	}

	return nil
}
func decodeAF14(fn int, r io.Reader) (Packet, error) {
	if fn == 1 {
		p := &RoutReadResp{}
		err := p.Decode(r)

		if err != nil {
			return nil, err
		}
		return p, nil
	}

	return nil, nil
}

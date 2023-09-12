package g13762

import (
	"encoding/binary"
	"io"
)

var _ Packet = (*RouteDataForwardReq)(nil)
var _ Packet = (*RouteDataForwardResp)(nil)

/**
* ! resp 指报文上行
* ! req 指报文下行
**/
type RouteDataForwardResp struct {
	// 报文通讯时长Ï
	Delay uint16
	// 通讯协议类型
	CT ProtocolType
	// 报文长度 内容
	Content []byte
}

// Decode implements Packet
func (resp *RouteDataForwardResp) Decode(r io.Reader) error {
	err := binary.Read(r, order, &resp.Delay)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &resp.CT)
	if err != nil {
		return err
	}
	var len uint8
	err = binary.Read(r, order, &len)
	if err != nil {
		return err
	}
	resp.Content = make([]byte, len)

	err = binary.Read(r, order, &resp.Content)
	if err != nil {
		return err
	}
	return err
}

// Encode implements Packet
func (resp *RouteDataForwardResp) Encode(w io.Writer) error {
	err := binary.Write(w, order, &resp.Delay)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &resp.CT)
	if err != nil {
		return err
	}
	var len uint8
	err = binary.Write(w, order, &len)
	if err != nil {
		return err
	}
	resp.Content = make([]byte, len)

	err = binary.Write(w, order, &resp.Content)
	if err != nil {
		return err
	}
	return err

}

func NewRouteDataForwardReq(ct ProtocolType, delay uint8, content []byte) (int, Packet) {
	return 1, &RouteDataForwardReq{
		CT:          ct,
		Delay:       delay,
		SubNodeSize: 0,
		Content:     content,
	}
}

type RouteDataForwardReq struct {
	// 通讯类型
	CT ProtocolType
	// 延迟相关
	Delay uint8
	// 附属节点数量
	SubNodeSize uint8
	// 附属节点地址
	SubNodeAddress [][6]byte
	// 报文长度 内容
	Content []byte
}

// Decode implements Packet
func (req *RouteDataForwardReq) Decode(r io.Reader) error {
	err := binary.Read(r, order, &req.CT)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &req.Delay)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &req.SubNodeSize)
	if err != nil {
		return err
	}
	req.SubNodeAddress = make([][6]byte, 0)
	for i := 0; i < int(req.SubNodeSize); i++ {
		var address [6]byte
		err := binary.Read(r, order, &address)
		if err != nil {
			return err
		}
		req.SubNodeAddress = append(req.SubNodeAddress, address)
	}
	var len uint8
	err = binary.Read(r, order, &len)
	if err != nil {
		return err
	}
	content := make([]byte, len)
	err = binary.Read(r, order, &content)
	if err != nil {
		return err
	}
	return err

}

// Encode implements Packet
func (req *RouteDataForwardReq) Encode(w io.Writer) error {
	err := binary.Write(w, order, &req.CT)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &req.Delay)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &req.SubNodeSize)
	if err != nil {
		return err
	}

	err = binary.Write(w, order, uint8(len(req.Content)))
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.BigEndian, req.Content)
	if err != nil {
		return err
	}
	return err
}
func decodeAF13(fn int, r io.Reader) (Packet, error) {
	if fn == 1 {
		p := &RouteDataForwardResp{}
		err := p.Decode(r)

		if err != nil {
			return nil, err
		}
		return p, nil
	}

	return nil, nil
}

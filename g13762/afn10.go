package g13762

import (
	"encoding/binary"
	"io"
)

var _ Packet = (*SubSizeResp)(nil)
var _ Packet = (*SubInfoReq)(nil)
var _ Packet = (*SubInfoResp)(nil)
var _ Packet = (*SubInfo)(nil)

// * 查询子节点数量报文 数据单元为空
func NewSubSizeReq() (int, Packet) {
	return 1, nil
}

// * 查询子节点信息
func NewSubInfoReq(index uint16, size uint8) (int, Packet) {
	return 2, &SubInfoReq{StartIndex: index, SubSize: size}
}

// 子节点数量查询响应
type SubSizeResp struct {
	SubSize uint8
	MaxSize uint8
}

// Decode implements Packet
func (resp *SubSizeResp) Decode(r io.Reader) error {
	return binary.Read(r, order, resp)
}

// Encode implements Packet
func (resp *SubSizeResp) Encode(w io.Writer) error {
	return binary.Write(w, order, resp)
}

// 子节点信息查询请求
type SubInfoReq struct {
	StartIndex uint16
	SubSize    uint8
}

// Decode implements Packet
func (req *SubInfoReq) Decode(r io.Reader) error {
	return binary.Read(r, order, req)
}

// Encode implements Packet
func (req *SubInfoReq) Encode(w io.Writer) error {
	return binary.Write(w, order, req)
}

type SubInfoResp struct {
	Total uint16
	Size  uint8
	Infos []SubInfo
}

// 解析报文
func (resp *SubInfoResp) Decode(r io.Reader) error {
	err := binary.Read(r, order, &resp.Total)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &resp.Size)
	if err != nil {
		return err
	}
	resp.Infos = make([]SubInfo, resp.Size)
	for i := 0; i < int(resp.Size); i++ {
		info := &SubInfo{}
		err = info.Decode(r)
		if err != nil {
			return err
		}
		resp.Infos[i] = *info
	}
	return nil

}

// Encode implements Packet
func (resp *SubInfoResp) Encode(w io.Writer) error {
	err := binary.Write(w, order, &resp.Total)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, uint8(len(resp.Infos)))
	if err != nil {
		return err
	}
	for _, si := range resp.Infos {
		err = si.Encode(w)
		if err != nil {
			return err
		}
	}
	// must be nill
	return nil
}

type SubInfo struct {
	Address [6]byte
	Bs      uint16
}

// Decode implements Packet
func (info *SubInfo) Decode(r io.Reader) error {
	err := binary.Read(r, binary.BigEndian, &info.Address)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &info.Bs)
	return err
}

// Encode implements Packet
func (info *SubInfo) Encode(w io.Writer) error {
	err := binary.Write(w, binary.BigEndian, &info.Address)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &info.Bs)
	return err
}
func decodeAF10(fn int, r io.Reader) (Packet, error) {
	
	if fn == 1 {
		p := &SubSizeResp{}
		err := p.Decode(r)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	if fn == 2 {
		p := &SubInfoResp{}
		err := p.Decode(r)
		if err != nil {
			return nil, err
		}
		return p, nil

	}
	return nil, nil
}

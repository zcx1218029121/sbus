package g13762

import (
	"encoding/binary"
	"io"
)

var _ Packet = (*AddSubNode)(nil)
var _ Packet = (*AddSubNodeReq)(nil)

func NewAddSubNodeReq(nodes ...AddSubNode) (int, Packet) {
	return 1, &AddSubNodeReq{
		SubNodes: nodes,
	}
}

type AddSubNodeReq struct {
	SubNodeSize uint8
	SubNodes    []AddSubNode
}

// Decode implements Packet
func (req *AddSubNodeReq) Decode(r io.Reader) error {
	err := binary.Read(r, order, &req.SubNodeSize)
	if err != nil {
		return err
	}
	req.SubNodes = make([]AddSubNode, req.SubNodeSize)
	for i := 0; i < int(req.SubNodeSize); i++ {
		node := &AddSubNode{}
		err = node.Decode(r)
		if err != nil {
			return err
		}
		req.SubNodes = append(req.SubNodes, *node)
	}

	return nil
}
// Encode implements Packet
func (req *AddSubNodeReq) Encode(w io.Writer) error {
	err := binary.Write(w, order, uint8(len(req.SubNodes)))
	if err != nil {
		return err
	}
	for _, node := range req.SubNodes {
		err = node.Encode(w)
		if err != nil {
			return err
		}
	}
	return nil
}

type AddSubNode struct {
	Address      [6]byte
	ProtocolType ProtocolType
}

// Decode implements Packet
func (add *AddSubNode) Decode(r io.Reader) error {
	return binary.Read(r, order, add)
}

// Encode implements Packet
func (add *AddSubNode) Encode(w io.Writer) error {
	return binary.Write(w, order, add)
}

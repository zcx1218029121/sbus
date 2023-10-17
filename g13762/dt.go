package g13762

import (
	"encoding/binary"
	"io"
)

var _ DT = (*dt)(nil)

type DT interface {
	Packet
	GetFn() int
}

func NewDt(fn uint8) DT {
	// 对应位的id
	return &dt{
		dt1: 1 << ((fn - 1) % 8),
		dt2: (fn - 1) / 8,
	}
}

// 数据类型 dt 私有实现
type dt struct {
	dt1 uint8
	dt2 uint8
}

// Decode implements Packet
func (dt *dt) Decode(r io.Reader) error {
	err := binary.Read(r, order, &dt.dt1)
	if err != nil {
		return err
	}
	err = binary.Read(r, order, &dt.dt2)
	if err != nil {
		return err
	}
	return nil

}

// Encode implements Packet
func (dt *dt) Encode(w io.Writer) error {
	err := binary.Write(w, order, &dt.dt1)
	if err != nil {
		return err
	}
	err = binary.Write(w, order, &dt.dt2)
	if err != nil {
		return err
	}
	return nil
}

// 获取fn
func (dt *dt) GetFn() int {
	for i := 7; i >= 0; i-- {
		if IsState(dt.dt1, uint16(i)) {
			return int(dt.dt2)*8 + i + 1
		}
	}
	return 0
}

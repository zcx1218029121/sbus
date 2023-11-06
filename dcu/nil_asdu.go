package dcu

import (
	"encoding/binary"
	"io"
)

var _ Asdu = (*NilAsdu)(nil)

type NilAsdu struct {
	AsduType AsduType
	Cot      Cot
}

// SetType implements Asdu
func (d *NilAsdu) SetType(asduType AsduType) {
	d.AsduType = asduType
}

// Decode implements Asdu
func (d *NilAsdu) Decode(r io.Reader) error {
	// AsduType was Decode in DcuPacket
	err := binary.Read(r, binary.LittleEndian, &d.Cot)
	if err != nil {
		return err
	}
	return err
}

// Encode implements Asdu
func (d *NilAsdu) Encode(w io.Writer) error {
	err := binary.Write(w, binary.LittleEndian, d.AsduType)
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, &d.Cot)
	if err != nil {
		return err
	}
	return err
}

// GetCot implements Asdu
func (d *NilAsdu) GetCot() Cot {
	return d.Cot
}

// GetType implements Asdu
func (d *NilAsdu) GetType() AsduType {
	return d.AsduType
}

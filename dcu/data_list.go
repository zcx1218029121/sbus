package dcu

import (
	"io"


)

var _ Packet = (*DataList)(nil)

type DataList struct {
	data    []Packet
	decoder func() Packet
}

func NewDataList(decoder func() Packet, size int) *DataList {
	return &DataList{
		decoder: decoder,
		data:    make([]Packet, size),
	}
}

// Decode implements Packet
func (d *DataList) Decode(r io.Reader) error {
	for i := 0; i < len(d.data); i++ {
		data := d.decoder()
		err := data.Decode(r)
		if err != nil {
			return err
		}
		d.data[i] = data
	}
	return nil
}

// Encode implements Packet
func (d *DataList) Encode(w io.Writer) error {
	for _, v := range d.data {
		err := v.Encode(w)
		if err != nil {
			return err
		}
	}
	return nil
}
func (d *DataList) GetLen() int {
	return len(d.data)
}
func (d *DataList) AddDatas() []Packet {
	return d.data
}

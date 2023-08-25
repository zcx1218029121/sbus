package trcb

import (
	"bytes"
	"encoding/binary"
)

type Number interface {
	float64 | float32 | int16 | int32 | uint16 | uint32 | int64 | uint64
}

func WriteData[T Number](data T, order binary.ByteOrder) []byte {
	bf := bytes.NewBuffer(make([]byte, 0))
	binary.Write(bf, order, data)
	return bf.Bytes()
}
func ReadData[T Number](bf *bytes.Buffer, order binary.ByteOrder) float64 {
	var data T
	binary.Read(bf, order, &data)
	return float64(data)
}

func WritePoint(p *Point, order binary.ByteOrder) []byte {
	value := p.Value / p.Rate
	switch p.Type {
	case Uint16:
		return WriteData(uint16(value), order)
	case Int16:
		return WriteData(int16(value), order)
	case Int32:
		return WriteData(int32(value), order)
	case Uint32:
		return WriteData(uint32(value), order)
	case Float32:
		return WriteData(float32(value), order)
	case Float64:
		return WriteData(value, order)
	case Int64:
		return WriteData(int64(value), order)
	case Uint64:
		return WriteData(uint64(value), order)
	}
	return nil
}

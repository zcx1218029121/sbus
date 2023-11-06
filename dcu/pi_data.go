package dcu

import (
	"encoding/binary"
	"io"
	"time"
)

var _ PiData = (*PiDataImpl)(nil)

type PiData interface {
	Packet
	GetId() uint32
	GetValue() float64
	GetTime() time.Time
}

type PiDataImpl struct {
	Id    uint32
	Value float64
}

func NewPiData(id uint32, value float64) PiData {
	return &PiDataImpl{Id: id, Value: value}
}

// GetTime implements PiData
func (p *PiDataImpl) GetTime() time.Time {
	return time.Now()
}

// GetId implements PiData
func (p *PiDataImpl) GetId() uint32 {
	return p.Id
}

// GetValue implements PiData
func (p *PiDataImpl) GetValue() float64 {
	return p.Value
}

type PiDataTime struct {
	PiData
	time time.Time
}

// Decode implements dcu.Asdu
func (p *PiDataImpl) Decode(r io.Reader) error {
	id, err := ReadUint32LE(r)
	if err != nil {
		return err
	}
	p.Id = id
	err = binary.Read(r, binary.BigEndian, &p.Value)
	return err
}

// Encode implements dcu.Asdu
func (p *PiDataImpl) Encode(w io.Writer) error {
	err := binary.Write(w, binary.LittleEndian, p.Id)
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, p.Value)
	return err

}

// Decode implements dcu.Asdu
func (p *PiDataTime) Decode(r io.Reader) error {
	err := p.PiData.Decode(r)
	if err != nil {
		return err
	}

	timeByte := make([]byte, 7)
	_, err = r.Read(timeByte)
	if err != nil {
		return err
	}
	p.time = ParseCP56Time2a(timeByte, time.UTC)
	return err
}

// Encode implements dcu.Asdu
func (p *PiDataTime) Encode(w io.Writer) error {
	err := p.PiData.Encode(w)
	if err != nil {
		return err
	}
	_, err = w.Write(CP56Time2a(p.time, time.UTC))
	return err

}

// GetTime implements PiData
func (p *PiDataTime) GetTime() time.Time {
	return p.time
}

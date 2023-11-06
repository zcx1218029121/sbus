package dcu

import (
	"encoding/binary"
	"io"
	"time"
)

var _ DiData = (*DiDataImpl)(nil)

type DiData interface {
	Packet
	GetId() uint32
	GetValue() byte
	GetTime() time.Time
}
type DiDataImpl struct {
	id    uint32
	value byte
}

// GetTime implements DiData
func (p *DiDataImpl) GetTime() time.Time {
	return time.Now()
}

func NewDiData(id uint32, value byte) DiData {
	return &DiDataImpl{
		id:    id,
		value: value,
	}
}
func NewDiDataTime(id uint32, value byte, time time.Time) DiData {
	return &DiDataTime{
		DiData: NewDiData(id, value),
		time:   time,
	}
}

// GetId implements DataItem
func (d *DiDataImpl) GetId() uint32 {
	return d.id
}

// GetValue implements DataItem
func (d *DiDataImpl) GetValue() byte {
	return d.value
}

type DiDataTime struct {
	DiData
	time time.Time
}

// Decode implements dcu.DataItem
func (p *DiDataImpl) Decode(r io.Reader) error {
	id, err := ReadUint32LE(r)
	if err != nil {
		return err
	}
	p.id = id
	err = binary.Read(r, binary.BigEndian, &p.value)
	return err
}

// Encode implements dcu.DataItem
func (p *DiDataImpl) Encode(w io.Writer) error {
	err := binary.Write(w, binary.LittleEndian, p.id)
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, p.value)
	return err
}

// Decode implements dcu.DataItem
func (p *DiDataTime) Decode(r io.Reader) error {
	err := p.DiData.Decode(r)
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

// Encode implements dcu.DataItem
func (p *DiDataTime) Encode(w io.Writer) error {
	err := p.DiData.Encode(w)
	if err != nil {
		return err
	}
	_, err = w.Write(CP56Time2a(p.time, time.UTC))
	return err
}

// GetTime implements DiData
func (p *DiDataTime) GetTime() time.Time {
	return p.time
}

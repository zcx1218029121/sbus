package dcu

import (
	"encoding/binary"
	"io"
	"time"
)

var _ AiData = (*AiDataImpl)(nil)

type AiData interface {
	Packet
	GetId() uint32
	GetValue() float32
	GetTime() time.Time
}

type AiDataImpl struct {
	id    uint32
	value float32
}

// GetTime implements AiData 无时标 item  返回当前时间
func (p *AiDataImpl) GetTime() time.Time {
	return time.Now()
}

// GetId implements AiData
func (p *AiDataImpl) GetId() uint32 {
	return p.id
}

// GetValue implements AiData
func (p *AiDataImpl) GetValue() float32 {
	return p.value
}

func NewAiData(id uint32, value float32) AiData {
	return &AiDataImpl{id: id, value: value}
}
func NewAiDataTime(id uint32, value float32, time time.Time) AiData {
	return &AiDataTime{
		AiData: NewAiData(id, value),
		time:   time,
	}
}

// Decode implements dcu.DataItem
func (p *AiDataImpl) Decode(r io.Reader) error {
	id, err := ReadUint32LE(r)
	if err != nil {
		return err
	}
	p.id = id
	err = binary.Read(r, binary.LittleEndian, &p.value)
	return err
}

// Encode implements dcu.DataItem
func (p *AiDataImpl) Encode(w io.Writer) error {
	err := binary.Write(w, binary.LittleEndian, &p.id)
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, &p.value)
	return err
}

type AiDataTime struct {
	AiData
	time time.Time
}

// Decode implements dcu.DataItem
func (p *AiDataTime) Decode(r io.Reader) error {
	err := p.AiData.Decode(r)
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
func (p *AiDataTime) Encode(w io.Writer) error {
	err := p.AiData.Encode(w)
	if err != nil {
		return err
	}
	_, err = w.Write(CP56Time2a(p.time, time.UTC))
	return err
}

// Encode implements dcu.DataItem
func (p *AiDataTime) GetTime() time.Time {
	return p.time
}

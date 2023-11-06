package dcu

import (
	"encoding/binary"
	"io"
	"time"
)

type GKStatus byte

const (
	GOOD GKStatus = 0
	BAD  GKStatus = 1
)

var (
	_ GKItem = (*GKItemImpl)(nil)
)

type GKItem interface {
	Packet
	GetMeterId() [6]byte
	GetGkValue() GKStatus
	GetTime() time.Time
}

type GKItemImpl struct {
	MeterId [6]byte
	GkValue GKStatus
}

// GetTime implements GKItem
func (*GKItemImpl) GetTime() time.Time {
	return time.Now()
}

// Decode implements GKItem
func (p *GKItemImpl) Decode(r io.Reader) error {
	err := binary.Read(r, binary.LittleEndian, &p.MeterId)
	if err != nil {
		return err
	}
	err = binary.Read(r, binary.LittleEndian, &p.GkValue)
	if err != nil {
		return err
	}
	return nil
}

// Encode implements GKItem
func (p *GKItemImpl) Encode(w io.Writer) error {
	err := binary.Write(w, binary.LittleEndian, &p.MeterId)
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, &p.GkValue)
	if err != nil {
		return err
	}
	return err
}

// GetGkValue implements GKItem
func (p *GKItemImpl) GetGkValue() GKStatus {
	return p.GkValue
}

// GetMeterId implements GKItem
func (p *GKItemImpl) GetMeterId() [6]byte {
	return p.MeterId
}

type GKItemTime struct {
	GKItemImpl
	time time.Time
}

// GetTime implements GKItem
func (p *GKItemTime) GetTime() time.Time {
	return p.time
}
func NewGKItem(MeterId [6]byte, value GKStatus) *GKItemImpl {
	return &GKItemImpl{
		MeterId: MeterId,
		GkValue: value,
	}
}
func NewGkItemWithTime(meterId [6]byte, value GKStatus, time time.Time) *GKItemTime {
	return &GKItemTime{
		GKItemImpl: *NewGKItem(meterId, value),
		time:       time,
	}
}

type GkBody struct {
	withTime bool
	NilAsdu
	GkItems []GKItem
}

// Decode implements Asdu
func (d *GkBody) Decode(r io.Reader) error {
	err := d.NilAsdu.Decode(r)
	if err != nil {
		return err
	}
	var num byte
	err = binary.Read(r, binary.LittleEndian, &num)
	if err != nil {
		return err
	}

	items := make([]GKItem, num)
	for i := 0; i < int(num); i++ {
		var item GKItem
		if !d.withTime {
			item = &GKItemImpl{}
			err = item.Decode(r)
			if err != nil {
				return err
			}

		} else {
			item = &GKItemTime{}
			err = item.Decode(r)
			if err != nil {
				return err
			}
		}
		items[i] = item
	}
	d.GkItems = items

	return nil
}

// Encode implements Asdu
func (d *GkBody) Encode(w io.Writer) error {
	err := d.NilAsdu.Encode(w)
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, byte(len(d.GkItems)))
	if err != nil {
		return err
	}
	for _, v := range d.GkItems {
		err = v.Encode(w)
		if err != nil {
			return err
		}
	}

	return err
}

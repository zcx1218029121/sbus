package dcu

import (
	"io"
	"time"
)

var _ Asdu = (*HitCommandAsdu)(nil)

type HitCommandAsdu struct {
	NilAsdu
	time time.Time
}

func NewHitCommandAsdu(cot Cot, time time.Time) Asdu {
	return &HitCommandAsdu{
		NilAsdu: NilAsdu{
			Cot:      cot,
			AsduType: HisCommand,
		},
		time: time,
	}
}

// Decode implements Asdu
func (d *HitCommandAsdu) Decode(r io.Reader) error {
	err := d.NilAsdu.Decode(r)
	if err != nil {
		return err
	}
	timeByte := make([]byte, 7)
	_, err = r.Read(timeByte)
	if err != nil {
		return err
	}
	d.time = ParseCP56Time2a(timeByte, time.UTC)
	return err
}

// Encode implements Asdu
func (d *HitCommandAsdu) Encode(w io.Writer) error {
	err := d.NilAsdu.Encode(w)
	if err != nil {
		return err
	}
	_, err = w.Write(CP56Time2a(d.time, time.UTC))
	return err
}

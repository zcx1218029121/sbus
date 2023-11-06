package dcu

import (
	"encoding/binary"
	"io"
)

var _ Asdu = (*MeasurementDataAsdu)(nil)
var _ Meter = (*Meterimpl)(nil)

type MeasurementDataAsdu struct {
	NilAsdu
	Meters []Meter
}

func NewMeasurementDataAsdu(cot Cot, meters ...Meter) Asdu {
	return &MeasurementDataAsdu{
		NilAsdu: NilAsdu{Cot: cot, AsduType: MeasurementData},
		Meters:  meters,
	}
}
func NewMeasurementDataTimeAsdu(cot Cot, meters ...Meter) Asdu {
	return &MeasurementDataAsdu{
		NilAsdu: NilAsdu{Cot: cot, AsduType: MeasurementDataT},
		Meters:  meters,
	}
}

// Decode implements dcu.Asdu
func (d *MeasurementDataAsdu) Decode(r io.Reader) error {
	err := d.NilAsdu.Decode(r)
	if err != nil {
		return err
	}
	var len byte
	err = binary.Read(r, binary.LittleEndian, &len)
	if err != nil {
		return err
	}
	d.Meters = make([]Meter, len)
	for i := 0; i < int(len); i++ {
		var m Meter
		if d.NilAsdu.GetType() == MeasurementData {
			m = &Meterimpl{withTime: false}
		} else {
			m = &Meterimpl{withTime: true}
		}

		err = m.Decode(r)
		if err != nil {
			return err
		}
		d.Meters[i] = m
	}

	return err

}

// Encode implements dcu.Asdu
func (d *MeasurementDataAsdu) Encode(w io.Writer) error {
	err := d.NilAsdu.Encode(w)
	if err != nil {
		return err
	}

	err = binary.Write(w, binary.LittleEndian, byte(len(d.Meters)))
	if err != nil {
		return err
	}
	for _, v := range d.Meters {
		err = v.Encode(w)
		if err != nil {
			return err
		}
	}
	return err
}

type Meter interface {
	Packet
	GetMeterId() []byte
	GetDiDatas() []DiData
	GetAiDatas() []AiData
	GetPiDatas() []PiData
}

func NewMeter(withTime bool, MeterId [6]byte, DiDatas []DiData, AiDatas []AiData, PiDatas []PiData) Meter {
	return &Meterimpl{
		withTime: withTime,
		MeterId:  MeterId,
		DiDatas:  DiDatas,
		AiDatas:  AiDatas,
		PiDatas:  PiDatas,
	}
}

type Meterimpl struct {
	withTime bool
	MeterId  [6]byte
	DiDatas  []DiData
	AiDatas  []AiData
	PiDatas  []PiData
}

// GetAiDatas implements Meter
func (m *Meterimpl) GetAiDatas() []AiData {
	return m.AiDatas
}

// GetDiDatas implements Meter
func (m *Meterimpl) GetDiDatas() []DiData {
	return m.DiDatas
}

// GetMeterId implements Meter
func (m *Meterimpl) GetMeterId() []byte {
	return m.MeterId[:]
}

// GetPiDatas implements Meter
func (m *Meterimpl) GetPiDatas() []PiData {
	return m.PiDatas
}

// Decode implements dcu.DataItem
func (m *Meterimpl) Decode(r io.Reader) error {
	err := binary.Read(r, binary.LittleEndian, &m.MeterId)
	if err != nil {
		return err
	}
	var (
		diNum byte
		aiNum byte
		piNum byte
	)
	err = binary.Read(r, binary.LittleEndian, &diNum)
	if err != nil {
		return err
	}
	err = binary.Read(r, binary.LittleEndian, &aiNum)
	if err != nil {
		return err
	}
	err = binary.Read(r, binary.LittleEndian, &piNum)
	if err != nil {
		return err
	}
	diDatas := make([]DiData, diNum)
	aiDatas := make([]AiData, aiNum)
	PiDatas := make([]PiData, piNum)

	for i := 0; i < int(diNum); i++ {

		var di DiData

		if m.withTime {
			di = &DiDataTime{}
		} else {
			di = &DiDataImpl{}
		}
		err := di.Decode(r)
		if err != nil {
			return err
		}
		diDatas[i] = di
	}
	for i := 0; i < int(aiNum); i++ {
		var ai AiData
		if m.withTime {
			ai = &AiDataTime{}
		} else {
			ai = &AiDataImpl{}
		}
		err := ai.Decode(r)
		if err != nil {
			return err
		}
		aiDatas[i] = ai
	}
	for i := 0; i < int(piNum); i++ {
		var pi PiData
		if m.withTime {
			pi = &PiDataTime{}
		} else {
			pi = &PiDataImpl{}
		}

		err := pi.Decode(r)
		if err != nil {
			return err
		}
		PiDatas[i] = pi
	}
	m.DiDatas = diDatas
	m.AiDatas = aiDatas
	m.PiDatas = PiDatas
	return nil

}

// Encode implements dcu.DataItem
func (m *Meterimpl) Encode(w io.Writer) error {
	_, err := w.Write(m.MeterId[:])
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, byte(len(m.DiDatas)))
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, byte(len(m.AiDatas)))
	if err != nil {
		return err
	}
	err = binary.Write(w, binary.LittleEndian, byte(len(m.PiDatas)))
	if err != nil {
		return err
	}
	for _, v := range m.DiDatas {
		err = v.Encode(w)
		if err != nil {
			return err
		}
	}
	for _, v := range m.AiDatas {
		err = v.Encode(w)
		if err != nil {
			return err
		}
	}
	for _, v := range m.PiDatas {
		err = v.Encode(w)
		if err != nil {
			return err
		}
	}
	return nil
}

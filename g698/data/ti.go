package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

//TI 间隔值
const (
	Seconds Enum = iota
	Minutes
	Hours
	Day
	Month
	Year
)

type TI struct {
	unit     Enum
	Interval LongUnsigned
}

func (sf TI) Encode(buffer *bytes.Buffer) error {
	var err error
	err = buffer.WriteByte(byte(sf.unit))
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Interval)
	if err != nil {
		return err
	}

	return err
}

func (sf TI) GetLen() int {
	return 2
}
func (sf TI) GetChoice() choice.Choice {
	return choice.TI
}
func DecodeTI(buffer *bytes.Buffer) (*TI, error) {
	var ti = &TI{}
	err := util.Read(buffer, &ti.unit)
	if err != nil {
		return nil, err
	}
	err = util.Write(buffer, &ti.Interval)
	if err != nil {
		return nil, err
	}

	return ti, nil
}

package data

import (
	"bytes"
	"trcb/g698/choice"
)

var _ Data = (*TimeTag)(nil)

type TimeTag struct {
	SendTime *DateTimeS
	TI       *TI
}

func (sf TimeTag) Encode(buffer *bytes.Buffer) error {
	err := sf.SendTime.Encode(buffer)
	if err != nil {
		return err
	}
	return sf.TI.Encode(buffer)
}
func (sf TimeTag) GetLen() int {
	return sf.SendTime.GetLen() + sf.TI.GetLen()
}
func (sf TimeTag) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeTimeTag(buffer *bytes.Buffer) (*TimeTag, error) {
	sendTime, err := DecodeDateTimeS(buffer)
	if err != nil {
		return nil, err
	}
	ti, err := DecodeTI(buffer)
	if err != nil {
		return nil, err
	}
	return &TimeTag{SendTime: sendTime, TI: ti}, nil

}

package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*DoubleLongUnsignedData)(nil)

type DoubleLongUnsignedData struct {
	Choice choice.Choice
	Value  DoubleLongUnsigned
}

func (d DoubleLongUnsignedData) GetLen() int {
	return 1 + 4
}

func (d DoubleLongUnsignedData) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &d.Choice)
	if err != nil {
		return err
	}
	return util.Write(buffer, &d.Value)
}

func (d DoubleLongUnsignedData) GetChoice() choice.Choice {
	return choice.DoubleLongUnsigned
}

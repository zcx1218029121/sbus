package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*UnsignedData)(nil)

type UnsignedData struct {
	Choice choice.Choice
	Value  Unsigned
}

func (u UnsignedData) GetLen() int {
	return 2
}

func (u UnsignedData) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &u.Choice)
	if err != nil {
		return err
	}
	return util.Write(buffer, &u.Value)
}

func (u UnsignedData) GetChoice() choice.Choice {
	return choice.Unsigned
}

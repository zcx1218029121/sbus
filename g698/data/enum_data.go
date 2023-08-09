package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*EnumData)(nil)

type EnumData struct {
	Choice choice.Choice
	Value  Enum
}

func (e EnumData) GetLen() int {
	return 2
}

func (e EnumData) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, e.Choice)
	if err != nil {
		return err
	}
	return util.Write(buffer, &e.Value)
}

func (e EnumData) GetChoice() choice.Choice {
	return choice.Enum
}

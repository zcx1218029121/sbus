package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*LongUnsignedData)(nil)

type LongUnsignedData struct {
	Choice choice.Choice
	Value  LongUnsigned
}

func (l LongUnsignedData) GetLen() int {
	return 3
}

func (l LongUnsignedData) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &l.Choice)
	if err != nil {
		return err
	}
	return util.Write(buffer, &l.Value)
}

func (l LongUnsignedData) GetChoice() choice.Choice {
	return choice.LongUnsigned
}

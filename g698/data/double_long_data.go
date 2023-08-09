package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*DoubleLong)(nil)

type DoubleLong struct {
	Choice choice.Choice
	Value  doubleLong
}

func (d DoubleLong) GetLen() int {
	return 4 + 1
}

func (d DoubleLong) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &d.Choice)
	if err != nil {
		return err
	}
	return util.Write(buffer, &d.Value)
}

func (d DoubleLong) GetChoice() choice.Choice {
	return choice.DoubleLong
}

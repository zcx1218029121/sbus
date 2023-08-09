package data

import (
	"bytes"
	"trcb/g698/choice"
)

var _ Data = (*OctetStringData)(nil)

type OctetStringData struct {
	Choice choice.Choice
}

func (o OctetStringData) GetLen() int {
	panic("implement me")
}

func (o OctetStringData) Encode(buffer *bytes.Buffer) error {
	panic("implement me")
}

func (o OctetStringData) GetChoice() choice.Choice {
	return choice.OctetString
}

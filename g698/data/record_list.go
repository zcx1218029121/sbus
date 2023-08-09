package data

import (
	"bytes"
	"trcb/g698/choice"
)

var _ Data = (*RecordList)(nil)

type RecordList struct {
}

func (r RecordList) GetLen() int {
	panic("implement me")
}

func (r RecordList) Encode(buffer *bytes.Buffer) error {
	panic("implement me")
}

func (r RecordList) GetChoice() choice.Choice {
	panic("implement me")
}

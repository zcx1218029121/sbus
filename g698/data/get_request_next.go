package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetRequestNext)(nil)

type GetRequestNext struct {
	PIID    PIID
	lastSeq LongUnsigned
}

func (g GetRequestNext) GetLen() int {
	return 1 + 2
}

func (g GetRequestNext) Encode(buffer *bytes.Buffer) error {
	next := &GetRequestNext{}
	err := util.Write(buffer, &next.PIID)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &next.lastSeq)
	return err
}

func (g GetRequestNext) GetChoice() choice.Choice {
	return choice.GetRequestNext
}
func DecodeGetRequestNext(buffer *bytes.Buffer) (*GetRequestNext, error) {
	next := &GetRequestNext{}
	err := util.Read(buffer, &next.PIID)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &next.lastSeq)
	return next, err
}

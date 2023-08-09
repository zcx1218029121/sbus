package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetResponseNormalList)(nil)

type GetResponseNormalList struct {
	PIIDACD  PIIDACD
	Sequence Sequence
}

func (g GetResponseNormalList) GetLen() int {
	return 1 + g.Sequence.GetLen()
}

func (g GetResponseNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIIDACD)
	if err != nil {
		return err
	}
	return g.Sequence.Encode(buffer)
}

func (g GetResponseNormalList) GetChoice() choice.Choice {
	return choice.GetResponseNormalList
}
func DecodeGetResponseNormalList(buffer *bytes.Buffer) (*GetResponseNormalList, error) {
	getResponseNormalList := &GetResponseNormalList{}
	err := util.Read(buffer, &getResponseNormalList.PIIDACD)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeAResultNormal(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	getResponseNormalList.Sequence = *seq
	return getResponseNormalList, err
}

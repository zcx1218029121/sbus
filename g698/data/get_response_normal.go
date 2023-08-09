package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

//check impl

var _ Data = (*GetResponseNormal)(nil)

const (
	Err byte = iota
	Ok
)

type GetResponseNormal struct {
	PIIDACD       PIIDACD
	AResultNormal AResultNormal
}

func (sf GetResponseNormal) Encode(bf *bytes.Buffer) error {

	return nil
}

func (sf GetResponseNormal) GetLen() int {
	return 1 + sf.AResultNormal.GetLen()
}

func (sf GetResponseNormal) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeGetResponseNormal(buffer *bytes.Buffer) (*GetResponseNormal, error) {
	getResponseNormal := &GetResponseNormal{}
	err := util.Read(buffer, &getResponseNormal.PIIDACD)
	if err != nil {
		return nil, err
	}
	aResultNormal, err := DecodeAResultNormal(buffer)
	if err != nil {
		return nil, err
	}
	getResponseNormal.AResultNormal = *aResultNormal
	return getResponseNormal, err

}

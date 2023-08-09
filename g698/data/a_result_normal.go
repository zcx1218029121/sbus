package data

import (
	"bytes"
	"trcb/g698/choice"
)

var _ Data = (*AResultNormal)(nil)

type AResultNormal struct {
	OAD       OAD
	GetResult GetResult
}

func (sf AResultNormal) GetLen() int {
	return sf.OAD.GetLen() + sf.GetResult.GetLen()
}

func (sf AResultNormal) Encode(bf *bytes.Buffer) error {
	err := sf.OAD.Encode(bf)
	if err != nil {
		return err
	}
	return sf.GetResult.Encode(bf)
}

func (sf AResultNormal) GetChoice() choice.Choice {
	return choice.Structure
}

func DecodeAResultNormal(bf *bytes.Buffer) (*AResultNormal, error) {
	oad, err := DecodeOad(bf)
	if err != nil {
		return nil, err
	}
	gr, err := DecodeGetResult(bf)
	if err != nil {
		return nil, err
	}
	return &AResultNormal{OAD: *oad, GetResult: *gr}, err

}

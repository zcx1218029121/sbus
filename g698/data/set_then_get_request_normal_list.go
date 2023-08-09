package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*SetThenGetRequestNormalList)(nil)
var _ Data = (*SetThenGetResponseNormalListItem)(nil)

type SetThenGetResponseNormalListItem struct {
	OAD           OAD
	Dar           Dar
	AResultNormal AResultNormal
}

func (s SetThenGetResponseNormalListItem) GetLen() int {
	return s.OAD.GetLen() + s.Dar.GetLen() + s.AResultNormal.GetLen()
}

func (s SetThenGetResponseNormalListItem) Encode(buffer *bytes.Buffer) error {
	err := s.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	err = s.Dar.Encode(buffer)
	if err != nil {
		return err
	}
	err = s.AResultNormal.Encode(buffer)
	return err
}

func (s SetThenGetResponseNormalListItem) GetChoice() choice.Choice {
	return choice.Structure
}

type SetThenGetRequestNormalList struct {
	PIID     PIID
	Sequence Sequence
}

func (s SetThenGetRequestNormalList) GetLen() int {
	return 1 + s.Sequence.GetLen()
}

func (s SetThenGetRequestNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &s.PIID)
	if err != nil {
		return err
	}
	return s.Sequence.Encode(buffer)
}

func (s SetThenGetRequestNormalList) GetChoice() choice.Choice {
	return choice.SetThenGetRequestNormalList
}
func DecodeSetThenGetResponseNormalListItem(buffer *bytes.Buffer) (*SetThenGetResponseNormalListItem, error) {
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	dar, err := DecodeDar(buffer)
	if err != nil {
		return nil, err
	}
	normal, err := DecodeAResultNormal(buffer)
	if err != nil {
		return nil, err
	}
	return &SetThenGetResponseNormalListItem{*oad, *dar, *normal}, err
}
func DecodeSetThenGetRequestNormalList(buffer *bytes.Buffer) (*SetThenGetRequestNormalList, error) {
	set := &SetThenGetRequestNormalList{}
	err := util.Read(buffer, &set.PIID)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeSetThenGetResponseNormalListItem(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	{
		set.Sequence = *seq

	}
	return set, nil
}

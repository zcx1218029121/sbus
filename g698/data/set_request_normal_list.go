package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*SetRequestNormalList)(nil)
var _ Data = (*SetRequestNormalItem)(nil)

type SetRequestNormalItem struct {
	OAD  OAD
	Data Data
}

func (s SetRequestNormalItem) GetLen() int {
	return s.OAD.GetLen() + s.Data.GetLen()
}

func (s SetRequestNormalItem) Encode(buffer *bytes.Buffer) error {
	err := s.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	err = s.Data.Encode(buffer)
	return err
}

func (s SetRequestNormalItem) GetChoice() choice.Choice {
	return choice.SetRequestNormal
}

type SetRequestNormalList struct {
	PIID     PIID
	Sequence Sequence
}

func (s SetRequestNormalList) GetLen() int {
	return 1 + s.Sequence.GetLen()
}

func (s SetRequestNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &s.PIID)
	if err != nil {
		return err
	}
	err = s.Sequence.Encode(buffer)
	return err
}

func (s SetRequestNormalList) GetChoice() choice.Choice {
	return choice.SetRequestNormalList
}
func DecodeSetRequestNormalItem(buffer *bytes.Buffer) (*SetRequestNormalItem, error) {
	item := &SetRequestNormalItem{}
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	content, err := DecodeData(buffer)
	if err != nil {
		return nil, err
	}
	{
		item.OAD = *oad
		item.Data = content

	}
	return item, nil
}
func DecodeSetRequestNormalList(buffer *bytes.Buffer) (*SetRequestNormalList, error) {
	list := &SetRequestNormalList{}
	err := util.Read(buffer, &list.PIID)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeSetRequestNormalItem(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	{
		list.Sequence = *seq
	}
	return list, nil
}

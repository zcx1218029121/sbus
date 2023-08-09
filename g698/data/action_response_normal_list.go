package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionResponseNormalList)(nil)
var _ Data = (*ActionResponseNormalListItem)(nil)

type ActionResponseNormalListItem struct {
	Omd  Omd
	Dar  Dar
	Data Optional
}

func (a ActionResponseNormalListItem) GetLen() int {
	return a.Omd.GetLen() + a.Data.GetLen() + a.Dar.GetLen()
}

func (a ActionResponseNormalListItem) Encode(buffer *bytes.Buffer) error {
	err := a.Omd.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.Dar.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.Data.Encode(buffer)
	return err

}

func (a ActionResponseNormalListItem) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeActionResponseNormalListItem(buffer *bytes.Buffer) (*ActionResponseNormalListItem, error) {
	omd, err := DecodeOmd(buffer)
	if err != nil {
		return nil, err
	}
	dar, err := DecodeDar(buffer)
	if err != nil {
		return nil, err
	}
	content, err := DecodeOptionalWithDecoder(buffer, func(buffer *bytes.Buffer) (Data, error) {
		return DecodeData(buffer)
	})
	if err != nil {
		return nil, err
	}

	return &ActionResponseNormalListItem{*omd, *dar, *content}, nil
}

type ActionResponseNormalList struct {
	PIIDACD  PIIDACD
	Sequence Sequence
}

func (a ActionResponseNormalList) GetLen() int {
	return 1 + a.Sequence.GetLen()
}

func (a ActionResponseNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &a.PIIDACD)
	if err != nil {
		return err
	}
	return a.Sequence.Encode(buffer)
}

func (a ActionResponseNormalList) GetChoice() choice.Choice {
	return choice.ActionResponseNormalList
}
func DecodeActionResponseNormalList(buffer *bytes.Buffer) (*ActionResponseNormalList, error) {
	list := &ActionResponseNormalList{}
	err := util.Read(buffer, &list.PIIDACD)
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeActionResponseNormalListItem(buffer)
	}, buffer)

	if err != nil {
		return nil, err
	}
	{
		list.Sequence = *seq
	}
	return list, err

}

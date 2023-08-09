package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionRequestNormalList)(nil)

var _ Data = (*ActionRequestNormalListItem)(nil)

type ActionRequestNormalListItem struct {
	Omd  Omd
	Data Data
}

func (a ActionRequestNormalListItem) GetLen() int {
	return a.Omd.GetLen() + a.Data.GetLen()
}

func (a ActionRequestNormalListItem) Encode(buffer *bytes.Buffer) error {
	err := a.Omd.Encode(buffer)
	if err != nil {
		return err
	}
	return a.Data.Encode(buffer)
}

func (a ActionRequestNormalListItem) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeActionRequestNormalListItem(buffer *bytes.Buffer) (*ActionRequestNormalListItem, error) {
	omd, err := DecodeOmd(buffer)
	if err != nil {
		return nil, err
	}
	content, err := DecodeData(buffer)
	if err != nil {
		return nil, err
	}
	return &ActionRequestNormalListItem{*omd, content}, nil
}

type ActionRequestNormalList struct {
	PIID     PIID
	Sequence Sequence
}

func (a ActionRequestNormalList) GetLen() int {
	return 1 + a.Sequence.GetLen()
}

func (a ActionRequestNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &a.PIID)
	if err != nil {
		return err
	}
	return a.Sequence.Encode(buffer)
}

func (a ActionRequestNormalList) GetChoice() choice.Choice {
	return choice.ActionRequestNormalList
}
func DecodeActionRequestNormalList(buffer *bytes.Buffer) (*ActionRequestNormalList, error) {
	list := &ActionRequestNormalList{}
	err := util.Read(buffer, &list.PIID)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeActionRequestNormalListItem(buffer)
	}, buffer)

	if err != nil {
		return nil, err
	}
	{
		list.Sequence = *seq

	}
	return list, err
}

package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionThenGetRequestNormalList)(nil)
var _ Data = (*ActionThenGetRequestNormalListItem)(nil)

type ActionThenGetRequestNormalListItem struct {
	Omd   Omd
	Param Data
	OAD   OAD
	Delay Unsigned
}

func (a ActionThenGetRequestNormalListItem) GetLen() int {
	return a.Omd.GetLen() + a.Param.GetLen() + a.OAD.GetLen() + 1
}

func (a ActionThenGetRequestNormalListItem) Encode(buffer *bytes.Buffer) error {
	err := a.Omd.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.Param.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &a.Delay)
	return err
}

func (a ActionThenGetRequestNormalListItem) GetChoice() choice.Choice {
	return choice.Structure
}

type ActionThenGetRequestNormalList struct {
	PIID     PIID
	Sequence Sequence
}

func (a ActionThenGetRequestNormalList) GetLen() int {
	return 1 + a.Sequence.GetLen()
}

func (a ActionThenGetRequestNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, a.PIID)
	if err != nil {
		return err
	}
	return a.Sequence.Encode(buffer)
}

func (a ActionThenGetRequestNormalList) GetChoice() choice.Choice {
	return choice.ActionThenGetRequestNormalList
}
func DecodeActionThenGetRequestNormalList(buffer *bytes.Buffer) (*ActionThenGetRequestNormalList, error) {
	list := &ActionThenGetRequestNormalList{}

	err := util.Read(buffer, list.PIID)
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
	return list, nil
}

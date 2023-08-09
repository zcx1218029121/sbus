package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionThenGetResponseNormalList)(nil)
var _ Data = (*ActionThenGetResponseNormalListItem)(nil)

type ActionThenGetResponseNormalListItem struct {
	Omd           Omd
	Dar           Dar
	Data          Optional
	AResultNormal AResultNormal
}

func (a ActionThenGetResponseNormalListItem) GetLen() int {
	return a.Omd.GetLen() + a.Dar.GetLen() + a.Data.GetLen() + a.AResultNormal.GetLen()
}

func (a ActionThenGetResponseNormalListItem) Encode(buffer *bytes.Buffer) error {
	err := a.Omd.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.Dar.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.Data.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.AResultNormal.Encode(buffer)
	return err
}

func (a ActionThenGetResponseNormalListItem) GetChoice() choice.Choice {
	return choice.Structure
}

type ActionThenGetResponseNormalList struct {
	PIIDACD  PIIDACD
	Sequence Sequence
}

func (a ActionThenGetResponseNormalList) GetLen() int {
	return 1 + a.Sequence.GetLen()
}

func (a ActionThenGetResponseNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &a.PIIDACD)
	if err != nil {
		return err
	}
	return a.Sequence.Encode(buffer)
}

func (a ActionThenGetResponseNormalList) GetChoice() choice.Choice {
	return choice.ActionThenGetResponseNormalList
}
func DecodeActionThenGetResponseNormalList(bf *bytes.Buffer) (*ActionThenGetResponseNormalList, error) {
	list := &ActionThenGetResponseNormalList{}
	err := util.Read(bf, &list.PIIDACD)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeActionThenGetResponseNormalListItem(buffer)
	}, bf)
	if err != nil {
		return nil, err
	}
	list.Sequence = *seq

	return list, nil
}
func DecodeActionThenGetResponseNormalListItem(buffer *bytes.Buffer) (*ActionThenGetResponseNormalListItem, error) {

	item := &ActionThenGetResponseNormalListItem{}
	{
		omd, err := DecodeOmd(buffer)
		if err != nil {
			return nil, err
		}
		dar, err := DecodeDar(buffer)
		if err != nil {
			return nil, err
		}
		data, err := DecodeOptionalWithDecoder(buffer, func(buffer *bytes.Buffer) (Data, error) {
			return DecodeData(buffer)
		})
		aResultNormal, err := DecodeAResultNormal(buffer)
		if err != nil {
			return nil, err
		}
		item.Omd = *omd
		item.Dar = *dar
		item.Data = *data
		item.AResultNormal = *aResultNormal
	}

	return item, nil

}

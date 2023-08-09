package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetRequestNormal)(nil)
var _ Data = (*GetRequestNormalList)(nil)

type GetRequestNormal struct {
	PIID PIID
	OAD  OAD
}

func (g GetRequestNormal) GetLen() int {
	return 1 + g.OAD.GetLen()
}

func (g GetRequestNormal) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIID)
	if err != nil {
		return err
	}
	err = g.OAD.Encode(buffer)
	return err
}

func (g GetRequestNormal) GetChoice() choice.Choice {
	return choice.GetRequestNormal
}
func DecodeGetRequestNormalData(buffer *bytes.Buffer) (*GetRequestNormal, error) {
	var getRequestNormalData = &GetRequestNormal{}
	err := util.Read(buffer, &getRequestNormalData.PIID)
	if err != nil {
		return nil, err
	}
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	getRequestNormalData.OAD = *oad
	return getRequestNormalData, err
}

type GetRequestNormalList struct {
	PIID     PIID
	Sequence Sequence
}

func (g GetRequestNormalList) GetLen() int {

	return 1 + g.Sequence.GetLen()
}

func (g GetRequestNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIID)
	if err != nil {
		return err
	}
	err = g.Sequence.Encode(buffer)
	if err != nil {
		return err
	}
	return err
}

func (g GetRequestNormalList) GetChoice() choice.Choice {
	return choice.GetRequestNormalList
}
func DecodeGetRequestNormalListData(buffer *bytes.Buffer) (*GetRequestNormalList, error) {
	data := &GetRequestNormalList{}
	err := util.Read(buffer, &data.PIID)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeOad(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	data.Sequence = *seq
	return data, nil
}

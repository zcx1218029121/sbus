package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionRequestNormal)(nil)

type ActionRequestNormal struct {
	PIID PIID
	Omd  Omd
	Data Data
}

func (a ActionRequestNormal) GetLen() int {
	return 1 + a.Omd.GetLen() + a.Data.GetLen()
}

func (a ActionRequestNormal) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &a.PIID)
	if err != nil {
		return err
	}
	err = a.Omd.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.Data.Encode(buffer)
	return err
}

func (a ActionRequestNormal) GetChoice() choice.Choice {
	return choice.ActionRequestNormal
}
func DecodeActionRequestNormal(buffer *bytes.Buffer) (*ActionRequestNormal, error) {
	actionRequestNormal := &ActionRequestNormal{}
	err := util.Read(buffer, &actionRequestNormal.PIID)
	if err != nil {
		return nil, err
	}
	omd, err := DecodeOmd(buffer)
	if err != nil {
		return nil, err
	}
	content, err := DecodeData(buffer)
	if err != nil {
		return nil, err
	}
	{
		actionRequestNormal.Omd = *omd
		actionRequestNormal.Data = content
	}

	return actionRequestNormal, nil

}

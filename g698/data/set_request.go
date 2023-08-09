package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*SetRequest)(nil)

type SetRequest struct {
	Choice choice.Choice
	Data   Data
}

func (s SetRequest) GetLen() int {
	return 1 + s.Data.GetLen()
}

func (s SetRequest) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &s.Choice)
	if err != nil {
		return err
	}
	return s.Data.Encode(buffer)
}

func (s SetRequest) GetChoice() choice.Choice {
	return choice.SetRequest
}

func DecodeSetRequest(buffer *bytes.Buffer) (*SetRequest, error) {
	setRequest := &SetRequest{}
	err := util.Read(buffer, &setRequest.Choice)
	if err != nil {
		return nil, err
	}
	var content Data
	switch setRequest.Choice {
	case choice.SetRequestNormal:
		content, err = DecodeSetRequestNormal(buffer)
	case choice.SetRequestNormalList:
		content, err = DecodeSetRequestNormalList(buffer)
	case choice.SetThenGetRequestNormalList:
		content, err = DecodeSetThenGetRequestNormalList(buffer)
	}
	{
		setRequest.Data = content
	}
	return setRequest, err
}

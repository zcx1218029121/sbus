package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionRequest)(nil)

type ActionRequest struct {
	Choice choice.Choice
	Data   Data
}

func (a ActionRequest) GetLen() int {
	return 1 + a.Data.GetLen()
}

func (a ActionRequest) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &a.Choice)
	if err != nil {
		return err
	}
	err = a.Data.Encode(buffer)
	return err
}

func (a ActionRequest) GetChoice() choice.Choice {
	return a.Choice
}
func DecodeActionRequest(buffer *bytes.Buffer) (*ActionRequest, error) {
	var actionRequest = &ActionRequest{}
	err := util.Read(buffer, &actionRequest.Choice)
	if err != nil {
		return nil, err
	}
	var content Data
	switch actionRequest.Choice {
	case choice.ActionRequestNormal:
		content, err = DecodeActionRequestNormal(buffer)
	case choice.ActionRequestNormalList:
		content, err = DecodeActionRequestNormalList(buffer)
	case choice.ActionThenGetRequestNormalList:
		content, err = DecodeActionThenGetRequestNormalList(buffer)
	}

	{
		actionRequest.Data = content
	}

	return actionRequest, err
}

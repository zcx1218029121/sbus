package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionResponse)(nil)

type ActionResponse struct {
	Choice choice.Choice
	Data   Data
}

func (a ActionResponse) GetLen() int {
	return 1 + a.Data.GetLen()
}

func (a ActionResponse) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &a.Choice)
	if err != nil {
		return err
	}
	return a.Data.Encode(buffer)
}

func (a ActionResponse) GetChoice() choice.Choice {
	return a.Choice
}
func DecodeActionResponse(buffer *bytes.Buffer) (*ActionResponse, error) {
	actionResponse := &ActionResponse{}
	var content Data
	err := util.Read(buffer, &actionResponse.Choice)
	if err != nil {
		return nil, err
	}
	switch actionResponse.Choice {
	case choice.ActionResponseNormal:
		content, err = DecodeActionResponseNormal(buffer)
	case choice.ActionResponseNormalList:
		content, err = DecodeActionResponseNormalList(buffer)
	case choice.ActionThenGetResponseNormalList:
		content, err = DecodeActionThenGetResponseNormalList(buffer)
	}
	{
		actionResponse.Data = content
	}
	return actionResponse, err
}

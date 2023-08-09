package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ProxyResponse)(nil)

type ProxyResponse struct {
	Choice choice.Choice
	Data   Data
}

func (p ProxyResponse) GetLen() int {
	return 1 + p.Data.GetLen()
}
func (p ProxyResponse) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.Choice)
	if err != nil {
		return err
	}
	return p.Data.Encode(buffer)
}

func (p ProxyResponse) GetChoice() choice.Choice {
	return p.Choice
}
func DecodeProxyResponse(buffer *bytes.Buffer) (*ProxyResponse, error) {
	var err error
	result := &ProxyResponse{}
	err = util.Read(buffer, &result.Choice)
	if err != nil {
		return nil, err
	}
	switch result.Choice {
	case choice.ProxyTransCommandResponse:
		result.Data, err = DecodeProxyTransCommandResponse(buffer)
	}

	return result, err

}

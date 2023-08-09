package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ProxyRequest)(nil)

type ProxyRequest struct {
	Choice choice.Choice
	Data   Data
}

func (p ProxyRequest) GetLen() int {
	return 1 + p.Data.GetLen()
}

func (p ProxyRequest) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.Choice)
	if err != nil {
		return err
	}
	return p.Data.Encode(buffer)
}

func (p ProxyRequest) GetChoice() choice.Choice {
	return p.Choice
}
func DecodeProxyRequest(buffer *bytes.Buffer) (*ProxyRequest, error) {
	return nil, nil
}

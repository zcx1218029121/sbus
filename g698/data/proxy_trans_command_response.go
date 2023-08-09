package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ProxyTransCommandResponse)(nil)

type ProxyTransCommandResponse struct {
	PIIDACD     PIIDACD
	OAD         *OAD
	TransResult TransResult
}

func (p *ProxyTransCommandResponse) GetLen() int {
	return 1 + p.OAD.GetLen() + p.TransResult.GetLen()
}

func (p *ProxyTransCommandResponse) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, &p.PIIDACD)
	if err != nil {
		return err
	}
	err = p.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	err = p.TransResult.Encode(buffer)
	return err
}

func (p *ProxyTransCommandResponse) GetChoice() choice.Choice {
	return choice.ProxyTransCommandResponse
}
func DecodeProxyTransCommandResponse(buffer *bytes.Buffer) (p *ProxyTransCommandResponse, e error) {
	p = &ProxyTransCommandResponse{}
	e = util.Read(buffer, &p.PIIDACD)
	if e != nil {
		return nil, e
	}
	p.OAD, e = DecodeOad(buffer)
	if e != nil {
		return nil, e
	}
	p.TransResult, e = DecodeTransResult(buffer)

	return p, e

}

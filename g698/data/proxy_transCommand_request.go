package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ProxyTransCommandRequest)(nil)

type ProxyTransCommandRequest struct {
	PIID          PIID
	OAD           OAD
	COMDCB        COMDCB
	UsRevTimeout  LongUnsigned
	UsByteTimeout LongUnsigned
	AucCmd        *OctetString
}

func NewProxyTransCommandRequest(PIID PIID, OAD OAD, comdcb COMDCB, UsRevTimeout LongUnsigned, UsByteTimeout LongUnsigned, AucCmd *OctetString) *ProxyTransCommandRequest {
	return &ProxyTransCommandRequest{PIID: PIID, OAD: OAD, COMDCB: comdcb, UsRevTimeout: UsRevTimeout, UsByteTimeout: UsByteTimeout, AucCmd: AucCmd}
}

func (p ProxyTransCommandRequest) GetLen() int {
	return 1 + p.OAD.GetLen() + 5 + 2 + 2 + p.AucCmd.GetLen()
}

func (p ProxyTransCommandRequest) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, &p.PIID)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &p.OAD)
	if err != nil {
		return err
	}
	err = p.COMDCB.Encode(buffer)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &p.UsRevTimeout)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &p.UsByteTimeout)
	if err != nil {
		return err
	}
	err = p.AucCmd.Encode(buffer)
	return err
}
func (p ProxyTransCommandRequest) GetChoice() choice.Choice {

	return choice.ProxyTransCommandRequest
}

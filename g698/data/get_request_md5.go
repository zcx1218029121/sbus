package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetRequestMD5)(nil)

type GetRequestMD5 struct {
	PIID PIID
	OAD  OAD
}

func (g GetRequestMD5) GetLen() int {
	return 1 + g.OAD.GetLen()
}

func (g GetRequestMD5) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, g.PIID)
	if err != nil {
		return err
	}
	err = g.OAD.Encode(buffer)
	return err
}

func (g GetRequestMD5) GetChoice() choice.Choice {
	return choice.GetRequestMD5
}
func DecodeGetRequestMD5(buffer *bytes.Buffer) (*GetRequestMD5, error) {
	md5 := &GetRequestMD5{}
	err := util.Read(buffer, &md5.PIID)
	if err != nil {
		return nil, err
	}
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	md5.OAD = *oad
	return md5, err
}

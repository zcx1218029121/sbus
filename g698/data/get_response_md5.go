package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetResponseMD5)(nil)

type GetResponseMD5 struct {
	PIIDACD PIIDACD
	OAD     OAD
	Choice  choice.Choice
	Data    Data
}

func (g GetResponseMD5) GetLen() int {
	return 1 + g.OAD.GetLen() + 1 + g.Data.GetLen()
}

func (g GetResponseMD5) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIIDACD)
	if err != nil {
		return err
	}
	err = g.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &g.Choice)
	if err != nil {
		return err
	}
	err = g.Data.Encode(buffer)
	return err
}

func (g GetResponseMD5) GetChoice() choice.Choice {
	return choice.GetResponseMD5
}
func DecodeGetResponseMD5(buffer *bytes.Buffer) (*GetResponseMD5, error) {
	md5 := &GetResponseMD5{}
	err := util.Read(buffer, &md5.PIIDACD)
	if err != nil {
		return nil, err
	}
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &md5.Choice)
	if err != nil {
		return nil, err
	}
	md5.OAD = *oad
	var content Data
	switch md5.Choice {
	case 0:
		content, err = DecodeDar(buffer)
	case 1:
		content, err = DecodeOctetString(buffer)

	}
	{
		md5.Data = content
	}
	return md5, err
}

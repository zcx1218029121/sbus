package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*SetRequestNormal)(nil)

type SetRequestNormal struct {
	Piid PIID
	OAD  OAD
	Data Data
}

func (s SetRequestNormal) GetLen() int {
	return 1 + s.OAD.GetLen() + s.Data.GetLen()
}

func (s SetRequestNormal) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &s.Piid)
	if err != nil {
		return err
	}
	err = s.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	return s.Data.Encode(buffer)
}

func (s SetRequestNormal) GetChoice() choice.Choice {
	return choice.SetRequestNormal
}
func DecodeSetRequestNormal(buffer *bytes.Buffer) (*SetRequestNormal, error) {
	normal := &SetRequestNormal{}
	err := util.Read(buffer, &normal.Piid)
	if err != nil {
		return nil, err
	}
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	content, err := DecodeData(buffer)
	if err != nil {
		return nil, err
	}
	{
		normal.OAD = *oad
		normal.Data = content
	}
	return normal, err

}

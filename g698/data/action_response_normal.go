package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ActionResponseNormal)(nil)

type ActionResponseNormal struct {
	PIIDACD  PIIDACD
	Omd      Omd
	Dar      Dar
	Optional Optional
}

func (a ActionResponseNormal) GetLen() int {
	return 1 + a.Omd.GetLen() + a.Dar.GetLen() + a.Optional.GetLen()
}

func (a ActionResponseNormal) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &a.PIIDACD)
	if err != nil {
		return err
	}
	err = a.Omd.Encode(buffer)
	if err != nil {
		return err
	}
	err = a.Dar.Encode(buffer)
	if err != nil {
		return err
	}
	return a.Optional.Encode(buffer)
}

func (a ActionResponseNormal) GetChoice() choice.Choice {
	return choice.ActionResponseNormal
}
func DecodeActionResponseNormal(buffer *bytes.Buffer) (*ActionResponseNormal, error) {
	normal := &ActionResponseNormal{}

	err := util.Read(buffer, &normal.PIIDACD)
	if err != nil {
		return nil, err
	}

	omd, err := DecodeOmd(buffer)
	if err != nil {
		return nil, err
	}
	dar, err := DecodeDar(buffer)
	if err != nil {
		return nil, err
	}
	opt, err := DecodeOptionalWithDecoder(buffer, func(buffer *bytes.Buffer) (Data, error) {
		return DecodeData(buffer)
	})
	if err != nil {
		return nil, err
	}

	{
		normal.Omd = *omd
		normal.Dar = *dar
		normal.Optional = *opt

	}
	return normal, err

}

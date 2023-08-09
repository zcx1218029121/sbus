package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetResponseNext)(nil)

type GetResponseNext struct {
	PIIDACD         PIIDACD
	EndTFrameMarker bool
	SeqFrame        LongUnsigned
	Choice          choice.Choice
	Data            Data
}

func (g GetResponseNext) GetLen() int {
	return 1 + 1 + 2 + 1 + g.Data.GetLen()
}

func (g GetResponseNext) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIIDACD)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &g.EndTFrameMarker)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &g.SeqFrame)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &g.Choice)
	if err != nil {
		return err
	}
	return g.Data.Encode(buffer)
}

func (g GetResponseNext) GetChoice() choice.Choice {
	return choice.GetResponseNext
}
func DecodeGetResponseNext(buffer *bytes.Buffer) (*GetResponseNext, error) {
	respNext := &GetResponseNext{}
	err := util.Read(buffer, &respNext.PIIDACD)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &respNext.EndTFrameMarker)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &respNext.SeqFrame)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &respNext.Choice)
	if err != nil {
		return nil, err
	}
	var content Data
	switch respNext.Choice {
	case choice.Dar:
		content, err = DecodeDar(buffer)
	case choice.AResultNormal:
		content, err = DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
			return DecodeAResultNormal(buffer)
		}, buffer)
	case choice.AResultRecord:
		content, err = DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
			return DecodeAResultRecord(buffer)
		}, buffer)

	}
	respNext.Data = content
	return respNext, err
}

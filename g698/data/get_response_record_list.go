package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetResponseRecordList)(nil)

type GetResponseRecordList struct {
	PIIDACD  PIIDACD
	Sequence Sequence
}

func (g GetResponseRecordList) GetLen() int {
	return 1 + g.Sequence.GetLen()
}

func (g GetResponseRecordList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIIDACD)
	if err != nil {
		return err
	}
	return g.Sequence.Encode(buffer)
}

func (g GetResponseRecordList) GetChoice() choice.Choice {
	return choice.GetResponseRecordList
}
func DecodeGetResponseRecordList(buffer *bytes.Buffer) (*GetResponseRecordList, error) {
	getResponseRecordList := &GetResponseRecordList{}
	err := util.Read(buffer, &getResponseRecordList.PIIDACD)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeAResultRecord(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	getResponseRecordList.Sequence = *seq
	return getResponseRecordList, err

}

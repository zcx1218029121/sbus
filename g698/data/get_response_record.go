package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetResponseRecord)(nil)

type GetResponseRecord struct {
	PIIDACD       PIIDACD
	AResultRecord AResultRecord
}

func (g GetResponseRecord) GetLen() int {
	return 1 + g.AResultRecord.GetLen()
}

func (g GetResponseRecord) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIIDACD)
	if err != nil {
		return err
	}
	return g.AResultRecord.Encode(buffer)
}

func (g GetResponseRecord) GetChoice() choice.Choice {
	return choice.GetResponseRecord
}
func DecodeGetResponseRecord(buffer *bytes.Buffer) (*GetResponseRecord, error) {
	getResponseRecord := &GetResponseRecord{}
	err := util.Read(buffer, &getResponseRecord.PIIDACD)
	if err != nil {
		return nil, err
	}
	aResultRecord, err := DecodeAResultRecord(buffer)
	if err != nil {
		return nil, err
	}
	getResponseRecord.AResultRecord = *aResultRecord
	return getResponseRecord, err
}

package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*AResultSimplifyRecord)(nil)
var _ Data = (*GetResponseSimplifyRecord)(nil)

type GetResponseSimplifyRecord struct {
	PIIDACD  PIIDACD
	Sequence Sequence
}

func (g GetResponseSimplifyRecord) GetLen() int {
	return 1 + g.Sequence.GetLen()
}

func (g GetResponseSimplifyRecord) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.PIIDACD)
	if err != nil {
		return err
	}
	err = g.Sequence.Encode(buffer)
	return err
}

func (g GetResponseSimplifyRecord) GetChoice() choice.Choice {
	return choice.GetResponseSimplifyRecord
}

type AResultSimplifyRecord struct {
	OAD    OAD
	RSD    RSD
	Road   Road
	Choice choice.Choice
	Data   Data
}

func (A AResultSimplifyRecord) GetLen() int {
	return A.OAD.GetLen() + A.RSD.GetLen() + A.Road.GetLen() + 1 + A.Data.GetLen()
}

func (A AResultSimplifyRecord) Encode(buffer *bytes.Buffer) error {
	err := A.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	err = A.RSD.Encode(buffer)
	if err != nil {
		return err
	}
	err = A.Road.Encode(buffer)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &A.Choice)
	if err != nil {
		return err
	}
	err = A.Data.Encode(buffer)
	return err
}

func (A AResultSimplifyRecord) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeGetResponseSimplifyRecord(buffer *bytes.Buffer) (*GetResponseSimplifyRecord, error) {
	simpleRecode := &GetResponseSimplifyRecord{}
	err := util.Read(buffer, &simpleRecode.PIIDACD)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeAResultSimplifyRecord(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	simpleRecode.Sequence = *seq

	return simpleRecode, err
}
func DecodeAResultSimplifyRecord(buffer *bytes.Buffer) (*AResultSimplifyRecord, error) {
	record := &AResultSimplifyRecord{}
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	rsd, err := DecodeRsd(buffer)
	if err != nil {
		return nil, err
	}
	road, err := DecodeRoad(buffer)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &record.Choice)
	if err != nil {
		return nil, err
	}
	var content Data
	switch record.Choice {
	case 0:
		content, err = DecodeDar(buffer)
	case 1:
		content, err = DecodeASimplifyRecordRowDataType(buffer)
	}
	{
		record.OAD = *oad
		record.RSD = *rsd
		record.Road = *road
		record.Data = content
	}

	return record, nil
}

type ASimplifyRecord struct {
	DataType          Sequence
	SimplifyRecordRow Sequence
}

func (A ASimplifyRecord) GetLen() int {
	return A.DataType.GetLen() + A.SimplifyRecordRow.GetLen()
}

func (A ASimplifyRecord) Encode(buffer *bytes.Buffer) error {
	err := A.DataType.Encode(buffer)
	if err != nil {
		return err
	}
	err = A.SimplifyRecordRow.Encode(buffer)
	return err
}

func (A ASimplifyRecord) GetChoice() choice.Choice {
	return choice.Array
}
func DecodeASimplifyRecordRowDataType(buffer *bytes.Buffer) (*ASimplifyRecord, error) {
	dataType, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		null := &NullData{}
		err := util.Read(buffer, &null.Choice)
		if err != nil {
			return nil, err
		}
		return null, err
	}, buffer)
	if err != nil {
		return nil, err
	}
	row, err := DecodeSequence(nil, buffer)
	if err != nil {
		return nil, err
	}
	return &ASimplifyRecord{DataType: *dataType, SimplifyRecordRow: *row}, err
}

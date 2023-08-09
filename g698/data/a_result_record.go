package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

type AResultRecord struct {
	OAD   OAD
	RCSD  RCSD
	state byte
	Data  Data
}
type ARecordRow struct {
	//数据条数
	DataNum  byte
	DataList []Data
}

func (sf AResultRecord) GetChoice() choice.Choice {
	return choice.Structure
}
func (sf ARecordRow) GetChoice() choice.Choice {
	return choice.Structure
}

func (sf AResultRecord) GetLen() int {
	return sf.OAD.GetLen() + sf.RCSD.GetLen() + 1 + sf.Data.GetLen()
}
func (sf ARecordRow) GetLen() int {
	l := 0
	for _, value := range sf.DataList {
		l += value.GetLen()
	}
	return l + 1 // add len 1
}

func (sf AResultRecord) Encode(bf *bytes.Buffer) error {
	var err error
	err = sf.OAD.Encode(bf)
	if err != nil {
		return err
	}
	err = sf.RCSD.Encode(bf)
	if err != nil {
		return err
	}
	err = util.Write(bf, sf.state)
	if err != nil {
		return err
	}
	return sf.Data.Encode(bf)
}
func (sf ARecordRow) Encode(bf *bytes.Buffer) error {
	err := util.Write(bf, sf.DataNum)
	if err != nil {
		return err
	}

	for _, v := range sf.DataList {
		err := v.Encode(bf)
		if err != nil {
			return err
		}
	}
	return nil
}

func DecodeAResultRecord(bf *bytes.Buffer) (*AResultRecord, error) {
	var oad *OAD
	var rcsd *RCSD
	var state byte
	var d Data
	oad, err := DecodeOad(bf)
	if err != nil {
		return nil, err
	}
	rcsd, err = DecodeRCSD(bf)
	if err != nil {
		return nil, err
	}

	err = util.Read(bf, &state)
	if err != nil {
		return nil, err
	}
	if state == 0 {
		//this return err DAR wapper in here
		d, err = DecodeDar(bf)
		if err != nil {
			return nil, err
		}
	} else {
		d, err = DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
			return DecodeARecordRowWithFixLen(buffer, rcsd.GetOadNum())
		}, bf)
		if err != nil {
			return nil, err
		}
	}
	return &AResultRecord{OAD: *oad, RCSD: *rcsd, state: state, Data: d}, err

}

func DecodeARecordRowWithFixLen(bf *bytes.Buffer, len int) (*ARecordRow, error) {
	row := &ARecordRow{}
	content := make([]Data, 0)
	if len == 0 {
		err := util.Read(bf, &row.DataNum)
		if err != nil {
			return nil, err
		}
		for i := byte(0); i < row.DataNum; i++ {
			data, err := DecodeData(bf)
			if err != nil {
				return nil, err
			}
			content = append(content, data)

		}
		row.DataList = content
		return row, err
	}

	for i := byte(0); i < byte(len); i++ {
		data, err := DecodeData(bf)
		if err != nil {
			return nil, err
		}
		content = append(content, data)
	}
	row.DataList = content
	return row, nil
}

package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetRecord)(nil)
var _ Data = (*GetRequestRecordList)(nil)

type GetRecord struct {
	PIID PIID
	OAD  OAD
	RSD  RSD
	Rcsd RCSD
}

func (g GetRecord) GetLen() int {
	return g.OAD.GetLen() + g.RSD.GetLen() + g.Rcsd.GetLen()
}

func (g GetRecord) Encode(buffer *bytes.Buffer) error {
	err := g.OAD.Encode(buffer)
	if err != nil {
		return err
	}
	err = g.RSD.Encode(buffer)
	if err != nil {
		return err
	}
	err = g.Rcsd.Encode(buffer)
	return err
}

func (g GetRecord) GetChoice() choice.Choice {
	return choice.GetRequestRecord
}
func DecodeGetRecord(buffer *bytes.Buffer) (*GetRecord, error) {
	var piid PIID
	err := util.Read(buffer, &piid)
	if err != nil {
		return nil, err
	}

	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}
	rsd, err := DecodeRsd(buffer)
	if err != nil {
		return nil, err
	}
	Rcsd, err := DecodeRCSD(buffer)
	if err != nil {
		return nil, err
	}
	return &GetRecord{PIID: piid, OAD: *oad, RSD: *rsd, Rcsd: *Rcsd}, err

}

type GetRequestRecordList struct {
	PIID     PIID
	Sequence Sequence
}

func (g GetRequestRecordList) GetLen() int {
	return 1 + g.Sequence.GetLen()
}

func (g GetRequestRecordList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, g.PIID)
	if err != nil {
		return err
	}
	err = g.Sequence.Encode(buffer)
	return err

}

func (g GetRequestRecordList) GetChoice() choice.Choice {
	return choice.GetRequestRecordList
}
func DecodeGetRequestRecordList(buffer *bytes.Buffer) (*GetRequestRecordList, error) {
	list := &GetRequestRecordList{}
	err := util.Read(buffer, &list.PIID)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeGetRecord(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	list.Sequence = *seq
	return list, nil
}

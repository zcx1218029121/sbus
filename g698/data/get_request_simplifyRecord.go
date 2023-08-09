package data

import (
	"bytes"
	"errors"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetRequestSimplifyRecord)(nil)
var _ Data = (*GetConsistentRecord)(nil)

type GetConsistentRecord struct {
	OAD  OAD
	RSD  RSD
	Road Road
}

func (g GetConsistentRecord) GetLen() int {
	return g.OAD.GetLen() + g.RSD.GetLen() + g.Road.GetLen()
}

func (g GetConsistentRecord) Encode(buffer *bytes.Buffer) error {
	if err := g.OAD.Encode(buffer); err != nil {
		return errors.New("GetConsistentRecord oad err")
	}
	if err := g.RSD.Encode(buffer); err != nil {
		return errors.New("GetConsistentRecord RSD err")
	}
	if err := g.Road.Encode(buffer); err != nil {
		return errors.New("GetConsistentRecord Road err")
	}
	return nil
}

func (g GetConsistentRecord) GetChoice() choice.Choice {
	return choice.Structure
}

type GetRequestSimplifyRecord struct {
	PIID                PIID
	GetConsistentRecord GetConsistentRecord
}

func (g GetRequestSimplifyRecord) GetLen() int {
	return 1 + g.GetConsistentRecord.GetLen()
}

func (g GetRequestSimplifyRecord) Encode(buffer *bytes.Buffer) error {
	if err := util.Write(buffer, g.PIID); err != nil {
		return err
	}
	return g.GetConsistentRecord.Encode(buffer)
}

func (g GetRequestSimplifyRecord) GetChoice() choice.Choice {
	return choice.GetRequestSimplifyRecord
}
func DecodeGetRequestSimplifyRecord(buffer *bytes.Buffer) (*GetRequestSimplifyRecord, error) {
	simpleRecord := &GetRequestSimplifyRecord{}
	err := util.Read(buffer, &simpleRecord.PIID)
	if err != nil {
		return nil, err
	}
	consistentRecord, err := DecodeGetConsistentRecord(buffer)
	if err != nil {
		return nil, err
	}
	return &GetRequestSimplifyRecord{GetConsistentRecord: *consistentRecord}, err
}
func DecodeGetConsistentRecord(buffer *bytes.Buffer) (*GetConsistentRecord, error) {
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
	return &GetConsistentRecord{OAD: *oad, RSD: *rsd, Road: *road}, err
}

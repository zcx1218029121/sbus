package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*PiIdData)(nil)

type PiIdData struct {
	PIID PIID
}

func (p PiIdData) GetLen() int {
	return 1
}

func (p PiIdData) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.PIID)
	return err
}

func (p PiIdData) GetChoice() choice.Choice {
	return choice.Structure
}

var _ Data = (*ReportResponseTransData)(nil)

type ReportResponseTransData struct {
	Sequence
}

func (r ReportResponseTransData) GetChoice() choice.Choice {
	return choice.ReportResponseTransData
}
func DecodeReportResponseTransData(buffer *bytes.Buffer) (*ReportResponseTransData, error) {
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		var piid = &PiIdData{}
		err := util.Read(buffer, &piid.PIID)
		return piid, err
	}, buffer)
	if err != nil {
		return nil, err
	}
	return &ReportResponseTransData{*seq}, err
}

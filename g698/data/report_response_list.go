package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ReportResponseList)(nil)

type ReportResponseList struct {
	PIID     PIID
	Sequence Sequence
}

func (r ReportResponseList) GetLen() int {
	return 1 + r.Sequence.GetLen()
}

func (r ReportResponseList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &r.PIID)
	if err != nil {
		return err
	}
	return r.Sequence.Encode(buffer)
}

func (r ReportResponseList) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeReportResponseList(buffer *bytes.Buffer) (*ReportResponseList, error) {
	item := &ReportResponseList{}
	err := util.Read(buffer, &item.PIID)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeOad(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	item.Sequence = *seq
	return item, err

}

//type ReportResponseList struct {
//	Sequence
//}
//
//func (r ReportResponseList) GetChoice() choice.Choice {
//	return choice.ReportResponseList
//}
//func DecodeDecodeReportResponseList(buffer *bytes.Buffer) (*ReportResponseList, error) {
//	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
//		return DecodeReportResponseListItem(buffer)
//	}, buffer)
//	if err != nil {
//		return nil, err
//	}
//	return &ReportResponseList{*seq}, err
//
//}

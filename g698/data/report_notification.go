package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ReportNotification)(nil)
var _ Data = (*ReportNotificationList)(nil)
var _ Data = (*ReportList)(nil)
var _ Data = (*ReportNotificationTransData)(nil)

type ReportNotificationTransData struct {
	PIIDACD  PIIDACD
	OAD      OAD
	Sequence Sequence
}

func (r ReportNotificationTransData) GetLen() int {
	return 1 + r.OAD.GetLen() + r.Sequence.GetLen()
}

func (r ReportNotificationTransData) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &r.PIIDACD)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &r.OAD)
	if err != nil {
		return err
	}
	err = r.Sequence.Encode(buffer)
	if err != nil {
		return err
	}
	return err
}

func (r ReportNotificationTransData) GetChoice() choice.Choice {
	panic("implement me")
}

type ReportList struct {
	PIIDACD  PIIDACD
	Sequence Sequence
}

func (r ReportList) GetLen() int {
	return 1 + 1 + r.Sequence.GetLen()
}

func (r ReportList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, r.PIIDACD)
	if err != nil {
		return err
	}
	return r.Sequence.Encode(buffer)
}

func (r ReportList) GetChoice() choice.Choice {
	panic("impl me")
}

type ReportNotification struct {
	Choice choice.Choice
	Data   Data
}

func (r ReportNotification) GetLen() int {
	return 1 + r.Data.GetLen()
}

func (r ReportNotification) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &r.Choice)
	if err != nil {
		return err
	}
	return r.Data.Encode(buffer)
}

func (r ReportNotification) GetChoice() choice.Choice {
	return r.Choice
}

type ReportNotificationList struct {
	*ReportList
}

func (r ReportNotificationList) GetChoice() choice.Choice {
	return choice.ReportNotificationList
}

type ReportNotificationRecordList struct {
	*ReportList
}

func (sf ReportNotificationRecordList) GetChoice() choice.Choice {
	return choice.ReportNotificationRecordList
}

func DecodeReportNotification(buffer *bytes.Buffer) (*ReportNotification, error) {
	var rn = &ReportNotification{}
	var content Data
	err := util.Read(buffer, &rn.Choice)
	if err != nil {
		return nil, err
	}
	switch rn.Choice {
	case choice.ReportNotificationList:
		content, err = DecodeReportNotificationList(buffer)
	case choice.ReportNotificationRecordList:
		content, err = DecodeReportNotificationRecordList(buffer)
	case choice.ReportNotificationTransData:
		content, err = DecodeReportNotificationTransData(buffer)
	case choice.ReportRequestClientService:
		panic("未实现")
	case choice.ReportNotificationSimplifyRecord:
		panic("未实现")
	}
	rn.Data = content
	return rn, err

}
func DecodeReportNotificationList(buffer *bytes.Buffer) (*ReportNotificationList, error) {
	var piidacd PIIDACD
	err := util.Read(buffer, &piidacd)
	if err != nil {
		return nil, err
	}
	sequence, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeAResultNormal(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	return &ReportNotificationList{&ReportList{PIIDACD: piidacd, Sequence: *sequence}}, nil
}

func DecodeReportNotificationRecordList(buffer *bytes.Buffer) (*ReportNotificationRecordList, error) {
	var piidacd PIIDACD
	err := util.Read(buffer, &piidacd)
	if err != nil {
		return nil, err
	}
	sequence, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeAResultRecord(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	return &ReportNotificationRecordList{&ReportList{PIIDACD: piidacd, Sequence: *sequence}}, nil
}

func DecodeReportNotificationTransData(buffer *bytes.Buffer) (*ReportNotificationTransData, error) {
	td := &ReportNotificationTransData{}
	err := util.Read(buffer, &td.PIIDACD)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &td.OAD)
	oad, err := DecodeOad(buffer)
	if err != nil {
		return nil, err
	}

	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeOctetString(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	td.OAD = *oad
	td.Sequence = *seq

	return &ReportNotificationTransData{Sequence: *seq}, nil

}

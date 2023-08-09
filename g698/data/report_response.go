package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ReportResponse)(nil)

type ReportResponse struct {
	Choice choice.Choice
	Data   Data
}

func (r ReportResponse) GetLen() int {
	return 1 + r.Data.GetLen()
}

func (r ReportResponse) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &r.Choice)
	if err != nil {
		return err
	}
	return r.Data.Encode(buffer)
}

func (r ReportResponse) GetChoice() choice.Choice {
	return choice.ReportResponse
}
func DecodeReportResponse(buffer *bytes.Buffer) (*ReportResponse, error) {
	resp := &ReportResponse{}
	err := util.Read(buffer, &resp.Choice)
	if err != nil {
		return nil, err
	}
	var content Data

	switch resp.Choice {
	case choice.ReportResponseList, choice.ReportResponseRecordList:
		content, err = DecodeReportResponseList(buffer)
	case choice.ReportResponseTransData:
		content, err = DecodeReportResponseTransData(buffer)
	case choice.ReportResponseClientService:
	case choice.ReportResponseSimplifyRecord:

	}
	resp.Data = content
	return resp, err
}

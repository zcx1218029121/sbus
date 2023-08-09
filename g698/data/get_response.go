package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetResponse)(nil)

type GetResponse struct {
	Choice choice.Choice
	Data   Data
}

func (g GetResponse) GetLen() int {

	return 1 + g.Data.GetLen()

}

func (g GetResponse) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.Choice)
	if err != nil {
		return err
	}
	return g.Data.Encode(buffer)
}

func (g GetResponse) GetChoice() choice.Choice {
	return g.Choice
}
func DecodeGetResponse(buffer *bytes.Buffer) (*GetResponse, error) {
	getRep := &GetResponse{}
	err := util.Read(buffer, &getRep.Choice)

	if err != nil {
		return nil, err
	}
	switch getRep.Choice {
	case choice.GetResponseNormal:
		content, err := DecodeGetResponseNormal(buffer)
		getRep.Data = *content
		getRep.Choice = choice.GetResponseNormal
		if err != nil {
			return nil, err
		}
	case choice.GetResponseNormalList:
		content, err := DecodeGetResponseNormalList(buffer)
		getRep.Data = *content
		getRep.Choice = choice.GetResponseNormalList
		if err != nil {
			return nil, err
		}

	case choice.GetResponseRecord:
		content, err := DecodeGetResponseRecord(buffer)
		getRep.Data = *content
		getRep.Choice = choice.GetResponseRecord
		if err != nil {
			return nil, err
		}

	case choice.GetResponseRecordList:
		content, err := DecodeGetResponseRecordList(buffer)
		getRep.Data = *content
		getRep.Choice = choice.GetResponseRecordList
		if err != nil {
			return nil, err
		}

	case choice.GetResponseNext:
		content, err := DecodeGetResponseNext(buffer)
		getRep.Data = *content
		getRep.Choice = choice.GetResponseNext
		if err != nil {
			return nil, err
		}

	case choice.GetResponseMD5:
		content, err := DecodeGetResponseMD5(buffer)
		getRep.Data = *content
		getRep.Choice = choice.GetResponseMD5
		if err != nil {
			return nil, err
		}

	case choice.GetResponseSimplifyRecord:
		content, err := DecodeGetResponseSimplifyRecord(buffer)
		getRep.Data = *content
		getRep.Choice = choice.GetResponseSimplifyRecord
		if err != nil {
			return nil, err
		}

	}

	return getRep, err
}

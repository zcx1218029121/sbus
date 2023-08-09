package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetRequest)(nil)

type GetRequest struct {
	Choice choice.Choice
	Data   Data
}

func (g GetRequest) GetLen() int {
	println("get read")
	println(1 + g.Data.GetLen())
	return 1 + g.Data.GetLen()
}

func (g GetRequest) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &g.Choice)
	if err != nil {
		return err
	}
	err = g.Data.Encode(buffer)
	if err != nil {
		return err
	}
	return err
}

func (g GetRequest) GetChoice() choice.Choice {
	return g.Choice
}

//DecodeGetRequest 解码getRequest
func DecodeGetRequest(buffer *bytes.Buffer) (*GetRequest, error) {
	var getRequest = &GetRequest{}
	err := util.Read(buffer, &getRequest.Choice)
	if err != nil {
		return nil, err
	}
	var content Data
	switch getRequest.Choice {
	case choice.GetRequestNormal:
		content, err = DecodeGetRequestNormalData(buffer)
	case choice.GetRequestNormalList:
		content, err = DecodeGetRequestNormalListData(buffer)
	case choice.GetRequestRecord:
		content, err = DecodeGetRecord(buffer)
	case choice.GetRequestRecordList:
		content, err = DecodeGetRequestRecordList(buffer)
	case choice.GetRequestNext:
		content, err = DecodeGetRequestNext(buffer)
	case choice.GetRequestMD5:
		content, err = DecodeGetRequestMD5(buffer)
	case choice.GetRequestSimplifyRecord:
		content, err = DecodeGetRequestSimplifyRecord(buffer)
	}
	getRequest.Data = content
	return getRequest, err
}

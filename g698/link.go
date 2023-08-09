package g698

import (
	"bytes"
	"time"
	"trcb/g698/choice"
	"trcb/g698/data"
	"trcb/g698/util"
)

const (
	Login data.Enum = iota
	Heart
	LoginOut
)

var _ data.Data = (*LinkRequest)(nil)
var _ data.Data = (*LinkResponse)(nil)

type LinkRequest struct {
	PIIDACD           data.PIIDACD
	LinkRequestType   data.Enum
	heartbeatInterval data.LongUnsigned
	requestTime       data.DateTime
}

func (sf LinkRequest) GetChoice() choice.Choice {
	return choice.LinkRequest
}

func (sf LinkRequest) GetHeartbeatInterval() data.LongUnsigned {
	return sf.heartbeatInterval
}

func (sf LinkRequest) GetrequestTime() data.DateTime {
	return sf.requestTime
}
func (sf LinkRequest) GetLen() int {
	return 1 + 1 + 2 + sf.requestTime.GetLen()
}
func (sf LinkRequest) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, sf.PIIDACD)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.LinkRequestType)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.heartbeatInterval)
	if err != nil {
		return err
	}
	return sf.requestTime.Encode(buffer)
}
func DecodeLinkRequest(buffer *bytes.Buffer) (*LinkRequest, error) {
	var err error
	linkRequset := &LinkRequest{}
	err = util.Read(buffer, &linkRequset.PIIDACD)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &linkRequset.LinkRequestType)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &linkRequset.heartbeatInterval)
	if err != nil {
		return nil, err
	}
	dateTime, err := data.DecodeDateTime(buffer)
	if err != nil {
		return nil, err
	} else {
		linkRequset.requestTime = *dateTime

	}

	return linkRequset, err
}

//LinkResponse 预连接响应
type LinkResponse struct {
	// PIID
	PIID data.PIID
	//返回 位串
	Result       byte
	RequestTime  data.DateTime
	RecvTime     data.DateTime
	ResponseTime data.DateTime
}

func (sf LinkResponse) GetChoice() choice.Choice {
	return choice.LinkResponse
}

// GetLen 连接报文响应
func (sf LinkResponse) GetLen() int {
	return 2 + 30
}

func DecodeLinkResponse(buffer *bytes.Buffer) (*LinkResponse, error) {
	var err error
	linkResp := &LinkResponse{}
	err = util.Read(buffer, &linkResp.PIID)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &linkResp.Result)
	if err != nil {
		return nil, err
	}

	//make date
	{

		RequestTime, err := data.DecodeDateTime(buffer)
		if err != nil {
			return nil, err
		}
		linkResp.RequestTime = *RequestTime

		RecvTime, err := data.DecodeDateTime(buffer)
		if err != nil {
			return nil, err
		}

		linkResp.RecvTime = *RecvTime
		ResponseTime, err := data.DecodeDateTime(buffer)
		if err != nil {
			return nil, err
		}
		linkResp.ResponseTime = *ResponseTime
	}
	return linkResp, err
}
func (sf LinkResponse) Encode(buffer *bytes.Buffer) error {
	var err error

	err = util.Write(buffer, sf.PIID)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Result)
	if err != nil {
		return err
	}
	err = sf.RequestTime.Encode(buffer)
	if err != nil {
		return err
	}
	err = sf.RecvTime.Encode(buffer)
	if err != nil {
		return err
	}
	err = sf.ResponseTime.Encode(buffer)
	if err != nil {
		return err
	}

	return err
}

func NewLinkResponse(PIID data.PIID, requestTime data.DateTime, recvTime data.DateTime, ResponseTime data.DateTime) *LinkResponse {
	return &LinkResponse{PIID: PIID, Result: 0x80, RequestTime: requestTime, RecvTime: recvTime, ResponseTime: ResponseTime}
}
func NewLinkRequest(p data.PIIDACD, time time.Time, heartbeatInterval data.LongUnsigned) *LinkRequest {
	return &LinkRequest{PIIDACD: p, LinkRequestType: Heart, heartbeatInterval: heartbeatInterval, requestTime: *data.NewDataTime(time)}
}

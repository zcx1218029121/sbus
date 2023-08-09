package g698

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/data"
	"trcb/g698/util"
)

type ApduDecoder func(*bytes.Buffer) (Apdu, error)

func DecodeApdu(bf *bytes.Buffer) (Apdu, error) {
	var c choice.Choice
	var err error
	err = util.Read(bf, &c)
	if err != nil {
		return nil, err
	}
	var content data.Data
	switch c {
	case choice.ConnectResponse:
		content, err = DecodeConnectResponse(bf)
		if err != nil {
			return nil, err
		}
		f, err := data.DecodeOptional(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptional(bf)
		if err != nil {
			return nil, err
		}
		return &ServerApdu{Choice: choice.ConnectResponse, Data: content, FollowReport: *f, TimeTag: *timeTag}, err
	case choice.LinkRequest:
		content, err = DecodeLinkRequest(bf)
	case choice.LinkResponse:
		content, err = DecodeLinkResponse(bf)
	case choice.ConnectRequest:
		content, err = DecodeConnectRequest(bf)
		timeTag, _ := data.DecodeOptional(bf)
		return &ClientApdu{Choice: c, Data: content, TimeTag: *timeTag}, nil
	case choice.ReportNotification:
		content, err = data.DecodeReportNotification(bf)
		if err != nil {
			return nil, err
		}
		f, err := data.DecodeOptional(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptionalWithDecoder(bf, func(buffer *bytes.Buffer) (data.Data, error) {
			return data.DecodeTimeTag(buffer)
		})
		if err != nil {
			return nil, err
		}
		return &ServerApdu{Choice: c, Data: content, FollowReport: *f, TimeTag: *timeTag}, err
	case choice.GetRequest:
		content, err = data.DecodeGetRequest(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptionalWithDecoder(bf, func(buffer *bytes.Buffer) (data.Data, error) {
			return data.DecodeTimeTag(buffer)
		})
		if err != nil {
			return nil, err
		}
		return &ClientApdu{Choice: c, Data: content, TimeTag: *timeTag}, nil
	case choice.GetResponse:
		content, err = data.DecodeGetResponse(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptionalWithDecoder(bf, func(buffer *bytes.Buffer) (data.Data, error) {
			return data.DecodeTimeTag(buffer)
		})
		if err != nil {
			return nil, err
		}
		return &ClientApdu{Choice: c, Data: content, TimeTag: *timeTag}, nil
	case choice.ActionRequest:
		content, err = data.DecodeActionRequest(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptionalWithDecoder(bf, func(buffer *bytes.Buffer) (data.Data, error) {
			return data.DecodeTimeTag(buffer)
		})
		if err != nil {
			return nil, err
		}
		return &ClientApdu{Choice: c, Data: content, TimeTag: *timeTag}, nil
	case choice.PackageRequest:
		content, err = data.DecodePackageRequest(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptionalWithDecoder(bf, func(buffer *bytes.Buffer) (data.Data, error) {
			return data.DecodeTimeTag(buffer)
		})
		if err != nil {
			return nil, err
		}
		return &ClientApdu{Choice: c, Data: content, TimeTag: *timeTag}, nil
	case choice.PackageResponse:
		content, err = data.DecodePackageResponse(bf)
		if err != nil {
			return nil, err
		}
		f, err := data.DecodeOptional(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptionalWithDecoder(bf, func(buffer *bytes.Buffer) (data.Data, error) {
			return data.DecodeTimeTag(buffer)
		})
		if err != nil {
			return nil, err
		}
		return &ServerApdu{Choice: c, Data: content, FollowReport: *f, TimeTag: *timeTag}, err
	case choice.ProxyResponse:
		content, err = data.DecodeProxyResponse(bf)
		if err != nil {
			return nil, err
		}
		f, err := data.DecodeOptional(bf)
		if err != nil {
			return nil, err
		}
		timeTag, err := data.DecodeOptionalWithDecoder(bf, func(buffer *bytes.Buffer) (data.Data, error) {
			return data.DecodeTimeTag(buffer)
		})
		if err != nil {
			return nil, err
		}
		return &ServerApdu{Choice: c, Data: content, FollowReport: *f, TimeTag: *timeTag}, err
	}

	return &LinkApdu{Choice: c, Data: content}, nil

}

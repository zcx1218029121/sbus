package g698

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/data"
	"trcb/g698/util"
)

var _ Apdu = (*ConnectRequest)(nil)
var _ Apdu = (*ConnectResponse)(nil)

var _ data.Info = (*AppConnectionInfo)(nil)

type AppConnectionInfo struct {
	ProtocolVersion     data.LongUnsigned
	ProtocolConformance data.BitString // fix len 64
	FunctionConformance data.BitString // fix len 128
	MaxSendPerFrame     data.LongUnsigned
	MaxReceivePerFrame  data.LongUnsigned
	MaxFrameNum         data.Unsigned
	MaxApduSize         data.LongUnsigned
	ConnectionTimeout   data.DoubleLongUnsigned
}

func (c AppConnectionInfo) GetLen() int {
	return 2 + 8 + 16 + 2 + 2 + 1 + 2 + 4
}

func (c AppConnectionInfo) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &c.ProtocolVersion)
	if err != nil {
		return err
	}
	err = c.ProtocolConformance.Encode(buffer)
	if err != nil {
		return err
	}
	err = c.FunctionConformance.Encode(buffer)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &c.MaxSendPerFrame)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &c.MaxReceivePerFrame)
	if err != nil {
		return err
	}

	err = util.Write(buffer, &c.MaxFrameNum)
	if err != nil {
		return err
	}

	err = util.Write(buffer, &c.MaxApduSize)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &c.ConnectionTimeout)
	if err != nil {
		return err
	}
	return nil
}
func DecodeAppConnectionInfo(bf *bytes.Buffer) (*AppConnectionInfo, error) {
	c := &AppConnectionInfo{}
	err := util.Read(bf, &c.ProtocolVersion)
	if err != nil {
		return nil, err
	}
	protocolConformance, err := data.DecodeBitStringWithFixLen(bf, 8)
	if err != nil {
		return nil, err
	}
	FunctionConformance, err := data.DecodeBitStringWithFixLen(bf, 16)
	if err != nil {
		return nil, err
	}

	err = util.Read(bf, &c.MaxSendPerFrame)
	if err != nil {
		return nil, err
	}
	err = util.Read(bf, &c.MaxReceivePerFrame)
	if err != nil {
		return nil, err
	}

	err = util.Read(bf, &c.MaxFrameNum)
	if err != nil {
		return nil, err
	}

	err = util.Read(bf, &c.MaxApduSize)
	if err != nil {
		return nil, err
	}
	err = util.Read(bf, &c.ConnectionTimeout)
	if err != nil {
		return nil, err
	}
	c.ProtocolConformance = *protocolConformance
	c.FunctionConformance = *FunctionConformance
	return c, err
}

type ConnectRequest struct {
	PIIDACD data.PIIDACD
	AppConnectionInfo
	ConnectMechanismInfo choice.ConnectMechanismInfo
}

func (c ConnectRequest) GetLen() int {
	return 2 + c.AppConnectionInfo.GetLen()
}

func (c ConnectRequest) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &c.PIIDACD)
	if err != nil {
		return err
	}
	err = c.AppConnectionInfo.Encode(buffer)
	if err != nil {
		return err
	}
	return util.Write(buffer, &c.ConnectMechanismInfo)
}

func (c ConnectRequest) GetChoice() choice.Choice {
	return choice.Structure
}

func DecodeConnectRequest(bf *bytes.Buffer) (*ConnectRequest, error) {
	var c = &ConnectRequest{}
	err := util.Read(bf, &c.PIIDACD)
	if err != nil {
		return nil, err
	}

	app, err := DecodeAppConnectionInfo(bf)
	if err != nil {
		return nil, err
	}
	err = util.Read(bf, &c.ConnectMechanismInfo)
	c.AppConnectionInfo = *app
	if err != nil {
		return nil, err
	}
	return c, nil
}

type ConnectResponse struct {
	PIIDACD        data.PIIDACD
	FactoryVersion data.FactoryVersion
	AppConnectionInfo
	ConnectResponseInfo data.ConnectResponseInfo
}

func (c ConnectResponse) GetLen() int {
	panic("implement me")
}

func (c ConnectResponse) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &c.PIIDACD)
	if err != nil {
		return err
	}
	err = c.FactoryVersion.Encode(buffer)
	if err != nil {
		return err
	}
	err = c.AppConnectionInfo.Encode(buffer)
	if err != nil {
		return err
	}
	return c.ConnectResponseInfo.Encode(buffer)

}

func (c ConnectResponse) GetChoice() choice.Choice {
	return choice.ConnectResponse
}
func DecodeConnectResponse(buffer *bytes.Buffer) (*ConnectResponse, error) {
	connResp := &ConnectResponse{}
	err := util.Read(buffer, &connResp.PIIDACD)
	if err != nil {
		return nil, err
	}
	fv, err := data.DecodeFactoryVersion(buffer)
	if err != nil {
		return nil, err
	}
	app, err := DecodeAppConnectionInfo(buffer)
	if err != nil {
		return nil, err
	}

	cri, err := data.DecodeConnectResponseInfo(buffer)
	if err != nil {
		return nil, err
	}
	connResp.AppConnectionInfo = *app
	connResp.ConnectResponseInfo = *cri
	connResp.FactoryVersion = *fv
	return connResp, err
}

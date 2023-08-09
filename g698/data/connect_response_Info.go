package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*ConnectResponseInfo)(nil)

type ConnectResponseInfo struct {
	ConnectResult byte
	SecurityData  Optional
}

func (c ConnectResponseInfo) GetLen() int {
	return 1 + c.SecurityData.GetLen()
}

func (c ConnectResponseInfo) Encode(buffer *bytes.Buffer) (err error) {
	err = util.Write(buffer, c.ConnectResult)
	if err != nil {
		return err
	}
	err = c.SecurityData.Encode(buffer)
	return
}

func (c ConnectResponseInfo) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeConnectResponseInfo(bf *bytes.Buffer) (*ConnectResponseInfo, error) {
	c := &ConnectResponseInfo{}
	err := util.Read(bf, &c.ConnectResult)
	if err != nil {
		return nil, err
	}
	op, err := DecodeOptional(bf)
	if err != nil {
		return nil, err
	}
	c.SecurityData = *op

	return c, err
}

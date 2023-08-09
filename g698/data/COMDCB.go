package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*COMDCB)(nil)

//baudrate,parity,data_bit,stop_bit,flow_control
type COMDCB struct {
	BaudRate    Enum
	Parity      Enum
	DataBit     Enum
	StopBit     Enum
	FlowControl Enum
}

func (C COMDCB) GetLen() int {
	return 5
}

func (C COMDCB) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, &C.BaudRate)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &C.Parity)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &C.DataBit)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &C.StopBit)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &C.FlowControl)
	if err != nil {
		return err
	}
	return err

}

func (C COMDCB) GetChoice() choice.Choice {
	return choice.Structure
}

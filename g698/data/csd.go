package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*CSD)(nil)

type CSD struct {
	Choice choice.Choice
	Data   Data
}

func (c CSD) GetLen() int {
	return 1 + c.Data.GetLen()
}

func (c CSD) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, c.Choice)
	if err != nil {
		return err
	}
	err = c.Data.Encode(buffer)
	if err != nil {
		return err
	}
	return err
}

func (c CSD) GetChoice() choice.Choice {
	return c.Choice
}
func DecodeCSD(buffer *bytes.Buffer) (*CSD, error) {
	var c choice.Choice
	var data Data
	err := util.Read(buffer, &c)
	if err != nil {
		return nil, err
	}
	if c == choice.OadData {
		data, err = DecodeOad(buffer)
	}
	if c == choice.RoadData {
		data, err = DecodeRoad(buffer)
	}
	return &CSD{Choice: c, Data: data}, err

}

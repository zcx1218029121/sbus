package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*GetResult)(nil)

const (
	dar byte = iota
	data
)

type GetResult struct {
	status byte
	Data   Data
}

func (sf GetResult) GetLen() int {
	if sf.status == dar {
		return 2
	}
	return 1 + sf.Data.GetLen()
}

func (sf GetResult) Encode(bf *bytes.Buffer) error {
	err := util.Write(bf, sf.status)
	if err != nil {
		return err
	}
	err = sf.Data.Encode(bf)
	if err != nil {
		return err
	}

	return sf.Data.Encode(bf)
}

func (sf GetResult) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeGetResult(bf *bytes.Buffer) (*GetResult, error) {
	var status byte
	err := util.Read(bf, &status)
	if err != nil {
		return nil, err
	}
	var content Data
	if status == dar {
		content, err = DecodeDar(bf)
		if err != nil {
			return nil, err
		}
		return &GetResult{status: status, Data: content}, err
	}
	content, err = DecodeData(bf)
	return &GetResult{status: status, Data: content}, err

}

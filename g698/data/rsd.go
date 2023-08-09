package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*RSD)(nil)

type RSD struct {
	Choice choice.Choice
}

func (r RSD) GetLen() int {
	return 1
}

func (r RSD) Encode(buffer *bytes.Buffer) error {
	return util.Write(buffer, r.Choice)
}

func (r RSD) GetChoice() choice.Choice {
	return choice.RSD
}
func DecodeRsd(buffer *bytes.Buffer) (*RSD, error) {
	rsd := &RSD{}
	err := util.Read(buffer, &rsd.Choice)
	if err != nil {
		return nil, err
	}
	return rsd, err
}

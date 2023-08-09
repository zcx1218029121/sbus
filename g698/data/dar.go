package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

type Dar struct {
	Date Enum
}

func (sf Dar) Encode(bf *bytes.Buffer) error {
	return util.Write(bf, sf.Date)
}
func (sf Dar) GetLen() int {
	return 1
}
func (sf Dar) GetChoice() choice.Choice {
	return choice.Unsigned
}

func DecodeDar(bf *bytes.Buffer) (*Dar, error) {
	dar := &Dar{}
	err := util.Read(bf, &dar.Date)
	if err != nil {
		return nil, err
	}
	return dar, nil

}

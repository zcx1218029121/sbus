package data

import (
	"bytes"
	"trcb/g698/choice"
)

var _ Data = (*TransResult)(nil)

type TransResult struct {
	Dar    Dar
	Result OctetString
}

func (t TransResult) GetLen() int {
	return 1 + t.Result.GetLen()
}

func (t TransResult) Encode(buffer *bytes.Buffer) error {
	var err error
	err = t.Dar.Encode(buffer)
	if err != nil {
		return err
	}
	err = t.Result.Encode(buffer)
	return err

}

func (t TransResult) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeTransResult(buffer *bytes.Buffer) (TransResult, error) {
	var err error
	dar, err := DecodeDar(buffer)
	if err != nil {
		return TransResult{}, err
	}
	if dar.Date == 1 {
		result, err := DecodeOctetString(buffer)
		if err != nil {
			return TransResult{}, err
		}
		return TransResult{Dar: *dar, Result: *result}, err
	}

	return TransResult{Dar: *dar, Result: OctetString{}}, err
}

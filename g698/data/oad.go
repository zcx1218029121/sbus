package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Info = (*RCSD)(nil)
var _ Data = (*OAD)(nil)

type RCSD struct {
	num     byte
	CSDList []CSD
}

type OAD struct {
	Oi        OI
	AttrId    Unsigned
	AttrIndex Unsigned
}

func (sf OAD) GetChoice() choice.Choice {
	return choice.OAD
}

func (sf RCSD) GetOadNum() int {
	return int(sf.num)
}

func (sf OAD) GetLen() int {
	return 4
}
func (sf OAD) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, &sf.Oi)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &sf.AttrId)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &sf.AttrIndex)
	if err != nil {
		return err
	}
	return nil
}
func DecodeOad(bf *bytes.Buffer) (*OAD, error) {
	var err error
	var oad = &OAD{}
	err = util.Read(bf, &oad.Oi)
	if err != nil {
		return nil, err
	}
	err = util.Read(bf, &oad.AttrId)
	if err != nil {
		return nil, err
	}
	err = util.Read(bf, &oad.AttrIndex)
	if err != nil {
		return nil, err
	}

	return oad, nil
}

func (sf RCSD) Encode(bf *bytes.Buffer) error {
	var err error
	err = util.Write(bf, sf.num)
	if err != nil {
		return err
	}
	for _, v := range sf.CSDList {
		err = v.Encode(bf)
	}
	return err
}
func (sf RCSD) GetLen() int {
	l := 0
	for _, csd := range sf.CSDList {
		l += csd.GetLen()
	}
	return 1 + l
}
func DecodeRCSD(bf *bytes.Buffer) (*RCSD, error) {
	var err error

	var num byte

	err = util.Read(bf, &num)
	if err != nil {
		return nil, err
	}
	var oadList = make([]CSD, 0)

	for i := byte(0); i < num; i++ {
		oad, err := DecodeCSD(bf)
		if err != nil {
			return nil, err
		}
		oadList = append(oadList, *oad)
	}

	return &RCSD{num: num, CSDList: oadList}, err
}

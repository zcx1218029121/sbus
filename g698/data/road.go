package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*Road)(nil)

//Road road
type Road struct {
	Oad     OAD
	Len     byte
	OadList []OAD
}

func (r Road) GetLen() int {
	return r.Oad.GetLen() + 1 + len(r.OadList)*3
}

func (r Road) Encode(buffer *bytes.Buffer) error {
	err := r.Oad.Encode(buffer)
	if err != nil {
		return err
	}
	err = util.Write(buffer, r.Len)
	if err != nil {
		return err
	}
	for _, o := range r.OadList {
		err = o.Encode(buffer)
		if err != nil {
			return err
		}
	}
	return err
}

func (r Road) GetChoice() choice.Choice {
	return choice.ROAD
}
func DecodeRoad(bf *bytes.Buffer) (*Road, error) {
	oad, err := DecodeOad(bf)
	if err != nil {
		return nil, err
	}
	var l byte
	err = util.Read(bf, &l)
	if err != nil {
		return nil, err
	}
	oadlist := make([]OAD, 0)
	for i := byte(0); i < l; i++ {
		o, err := DecodeOad(bf)
		if err != nil {
			return nil, err
		}
		oadlist = append(oadlist, *o)
	}
	return &Road{*oad, l, oadlist}, err
}

package data

import (
	"bytes"
	"trcb/g698/util"
)

type Omd struct {
	Oi         OI
	MethodsId  Unsigned
	OptingMode Unsigned
}

func (sf Omd) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, sf.Oi)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.MethodsId)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.OptingMode)
	if err != nil {
		return err
	}
	return err
}

func (sf Omd) GetLen() int {
	return 3
}
func DecodeOmd(buffer *bytes.Buffer) (*Omd, error) {
	omd := &Omd{}
	err := util.Read(buffer, &omd.Oi)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &omd.MethodsId)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &omd.OptingMode)
	return omd, err

}

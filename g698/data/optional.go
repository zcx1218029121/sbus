package data

import (
	"bytes"
	"trcb/g698/util"
)

const (
	NotToChoose byte = 0
)

var _ Info = (*Optional)(nil)

//Optional 可选数据
type Optional struct {
	has  byte
	Data Data
}

func (o Optional) GetLen() int {
	if o.Data == nil {
		return 1
	}
	return 1 + o.Data.GetLen()
}

func (o Optional) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, o.has)
	if err != nil {
		return err
	}
	if o.has != NotToChoose {
		err = o.Data.Encode(buffer)
		if err != nil {
			return err
		}
	}
	return nil
}
func DecodeOptional(buffer *bytes.Buffer) (*Optional, error) {
	var opt = &Optional{}
	err := util.Read(buffer, &opt.has)
	if err != nil {
		return nil, err
	}
	if opt.has == 0 {
		return opt, err
	}
	content, err := DecodeData(buffer)
	if err != nil {
		return nil, err
	}
	opt.Data = content
	return opt, nil
}
func DecodeOptionalWithDecoder(buffer *bytes.Buffer, decoder Decoder) (*Optional, error) {
	var opt = &Optional{}
	err := util.Read(buffer, &opt.has)
	if err != nil {
		return nil, err
	}
	if opt.has == 0 {
		return opt, err
	}
	content, err := decoder(buffer)
	if err != nil {
		return nil, err
	}
	opt.Data = content
	return opt, err

}
func NewOptional(data Data) *Optional {
	if data == nil {
		return &Optional{has: 0}
	}
	return &Optional{has: 1, Data: data}
}

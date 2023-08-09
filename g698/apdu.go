package g698

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/data"
	"trcb/g698/util"
)

var _ Apdu = (*FramingWapper)(nil)
var _ Apdu = (*LinkApdu)(nil)
var _ Apdu = (*ClientApdu)(nil)
var _ Apdu = (*ServerApdu)(nil)

type Apdu interface {
	data.Data
}

//分Frame 格式
type FramingWapper struct {
	Framing *Framing
	Apdu    Apdu
}

func (sf FramingWapper) GetChoice() choice.Choice {
	return sf.Apdu.GetChoice()
}

func (sf FramingWapper) Encode(bf *bytes.Buffer) error {
	if sf.Framing != nil {
		err := sf.Framing.Encode(bf)
		if err != nil {
			return err
		}
	}
	return sf.Apdu.Encode(bf)
}
func (sf FramingWapper) GetLen() int {
	l := 0
	if sf.Framing != nil {
		l += sf.Framing.GetLen()
	}
	l += sf.Apdu.GetLen()
	return l
}

//LinkApdu
type LinkApdu struct {
	Choice choice.Choice
	Data   data.Data
}

func (sf LinkApdu) GetChoice() choice.Choice {
	return sf.Choice
}

func (sf LinkApdu) Encode(bf *bytes.Buffer) error {
	err := util.Write(bf, sf.Choice)
	if err != nil {
		return err
	}
	return sf.Data.Encode(bf)
}
func (sf LinkApdu) GetLen() int {
	return 1 + sf.Data.GetLen()
}

func DecodeFramingWapper(bf *bytes.Buffer, control Control) (*FramingWapper, error) {
	var err error
	var f *Framing
	// 如果表示有分Frame传输
	if control.HasNext {
		f, err = DecodeFraming(bf)
		if err != nil {
			return nil, err
		}
	}
	//var apduDecoder ApduDecoder
	//var ok bool
	//if apduDecoder, ok = ApduDecoderRegistry[control.Fun]; !ok {
	//	panic(fmt.Sprintf("未定义的解码器:%d", control.Fun))
	//}
	apdu, err := DecodeApdu(bf)
	if err != nil {
		return nil, err
	}
	return &FramingWapper{Framing: f, Apdu: apdu}, nil
}

type ClientApdu struct {
	Choice  choice.Choice
	Data    data.Data
	TimeTag data.Optional
}

func (c ClientApdu) GetChoice() choice.Choice {
	return c.Choice
}

func (c ClientApdu) GetLen() int {
	return 1 + c.Data.GetLen() + c.TimeTag.GetLen()
}

func (c ClientApdu) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &c.Choice)
	if err != nil {
		return err
	}
	err = c.Data.Encode(buffer)
	if err != nil {
		return err
	}
	err = c.TimeTag.Encode(buffer)
	if err != nil {
		return err
	}
	return err
}

type ServerApdu struct {
	Choice       choice.Choice
	Data         data.Data
	FollowReport data.Optional
	TimeTag      data.Optional
}

func (s ServerApdu) GetLen() int {
	return 1 + s.Data.GetLen() + s.FollowReport.GetLen() + s.TimeTag.GetLen()
}

func (s ServerApdu) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, s.Choice)
	if err != nil {
		return err
	}
	err = s.Data.Encode(buffer)
	if err != nil {
		return err
	}
	err = s.FollowReport.Encode(buffer)
	if err != nil {
		return err
	}
	return s.TimeTag.Encode(buffer)

}

func (s ServerApdu) GetChoice() choice.Choice {
	return s.Choice
}

type FollowReport struct {
	Choice       choice.Choice
	ResultNormal data.AResultNormal
}

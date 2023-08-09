package data

import (
	"bytes"
	"log"
	"trcb/g698/choice"
	"trcb/g698/util"
)

type DataDecoder func(*bytes.Buffer) (Data, error)

var DataDecoderRegistry = make(map[choice.Choice]DataDecoder)

func init() {
	//NULL  Data
	DataDecoderRegistry[choice.NULL] = func(b *bytes.Buffer) (Data, error) {
		return &NullData{Choice: choice.NULL}, nil
	}
	//Array data
	DataDecoderRegistry[choice.Array] = func(b *bytes.Buffer) (Data, error) {
		return DecodeSequence(nil, b)
	}

	//Unsigned Decode
	DataDecoderRegistry[choice.Unsigned] = func(b *bytes.Buffer) (Data, error) {
		var unsigned = &UnsignedData{Choice: choice.Unsigned}
		err := util.Read(b, &unsigned.Value)
		if err != nil {
			return nil, err
		}
		return unsigned, nil
	}
	//LongUnsigned Decode
	DataDecoderRegistry[choice.LongUnsigned] = func(b *bytes.Buffer) (Data, error) {
		var unsigned = &LongUnsignedData{Choice: choice.LongUnsigned}
		err := util.Read(b, &unsigned.Value)
		if err != nil {
			return nil, err
		}
		return unsigned, nil
	}
	//DoubleLong
	DataDecoderRegistry[choice.DoubleLong] = func(b *bytes.Buffer) (Data, error) {
		var d = &DoubleLong{Choice: choice.DoubleLong}
		err := util.Read(b, &d.Value)
		if err != nil {
			return nil, err
		}
		return d, nil
	}
	//DoubleLongUnsigned
	DataDecoderRegistry[choice.DoubleLongUnsigned] = func(b *bytes.Buffer) (Data, error) {
		var d = &DoubleLongUnsignedData{Choice: choice.DoubleLongUnsigned}
		err := util.Read(b, &d.Value)
		if err != nil {
			return nil, err
		}
		return d, nil
	}
	//DateTimeS
	DataDecoderRegistry[choice.DateTimeS] = func(buffer *bytes.Buffer) (Data, error) {
		dataTimeS, err := DecodeDateTimeS(buffer)
		if err != nil {
			return nil, err
		}
		return dataTimeS, err
	}

	DataDecoderRegistry[choice.Structure] = func(b *bytes.Buffer) (Data, error) {
		seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
			return DecodeData(buffer)
		}, b)
		if err != nil {
			return nil, err
		}
		return seq, nil

	}
	DataDecoderRegistry[choice.OAD] = func(b *bytes.Buffer) (Data, error) {
		oad, err := DecodeOad(b)
		if err != nil {
			return nil, err
		}
		return oad, nil

	}
	DataDecoderRegistry[choice.Enum] = func(b *bytes.Buffer) (Data, error) {
		var d = &EnumData{Choice: choice.Enum}
		err := util.Read(b, &d.Value)
		if err != nil {
			return nil, err
		}
		return d, nil
	}
}
func DecodeData(bf *bytes.Buffer) (Data, error) {
	var choice choice.Choice
	err := util.Read(bf, &choice)
	if err != nil {
		return nil, err
	}
	defer func() {
		if r := recover(); r != nil {
			log.Println(r)
		}
	}()
	return DataDecoderRegistry[choice](bf)

}

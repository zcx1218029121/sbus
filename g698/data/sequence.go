package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*Sequence)(nil)

type Decoder func(buffer *bytes.Buffer) (Data, error)
type Sequence struct {
	HasSize     bool
	sequenceLen byte
	List        []Data
	Decoder     Decoder `json:"-"`
}

func (s Sequence) GetLen() int {
	l := 1
	for _, d := range s.List {
		l += d.GetLen()
	}
	return l
}
func (s *Sequence) AddItem(data Data) {
	s.List = append(s.List, data)
}
func (s *Sequence) Encode(buffer *bytes.Buffer) error {
	var err error
	if s.HasSize {
		err = util.Write(buffer, byte(len(s.List)))
	}

	if err != nil {
		return err
	}
	for _, d := range s.List {
		err = d.Encode(buffer)
		if err != nil {
			return err
		}
	}
	return err
}

func (s Sequence) GetChoice() choice.Choice {
	return choice.Array
}
func NewSequence(decoder Decoder) *Sequence {
	return &Sequence{Decoder: decoder}
}

//DecodeSequence
func DecodeSequence(decoder Decoder, buffer *bytes.Buffer) (*Sequence, error) {
	var sequenceLen byte
	err := util.Read(buffer, &sequenceLen)

	list := make([]Data, 0)
	if err != nil {
		return nil, err
	}
	for i := byte(0); i < sequenceLen; i++ {
		if decoder != nil {
			data, err := decoder(buffer)
			if err != nil {
				return nil, err
			}
			list = append(list, data)
		} else {
			data, err := DecodeData(buffer)
			if err != nil {
				return nil, err
			}
			list = append(list, data)
		}
	}
	return &Sequence{sequenceLen: sequenceLen, List: list, Decoder: decoder}, err
}
func DecodeSequenceWithLen(decoder Decoder, buffer *bytes.Buffer, len byte) (*Sequence, error) {
	var err error
	list := make([]Data, 0)

	for i := byte(0); i < len; i++ {
		if decoder != nil {
			data, err := decoder(buffer)
			if err != nil {
				return nil, err
			}
			list = append(list, data)
		} else {
			data, err := DecodeData(buffer)
			if err != nil {
				return nil, err
			}
			list = append(list, data)
		}
	}
	return &Sequence{sequenceLen: len, List: list, Decoder: decoder}, err
}

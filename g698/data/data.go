package data

//此处只定义基本数据类型在这里
import (
	"bytes"
	"fmt"
	"trcb/g698/choice"
	"trcb/g698/util"
)

type (
	doubleLong         int32
	DoubleLongUnsigned uint32
	integer            int8
	long               int16
	Unsigned           uint8
	LongUnsigned       uint16
	long64             int64
	long64Unsigned     uint16
	Enum               byte
	PIIDACD            Unsigned
	OI                 LongUnsigned
	PIID               Unsigned
)

var _ Data = (*VisibleString)(nil)

//OctetString
var _ Data = (*OctetString)(nil)
var _ Data = (*Dar)(nil)
var _ Data = (*BitString)(nil)

//Info 基本数据类型 定义基本的加码数据
type Info interface {
	GetLen() int
	Encode(buffer *bytes.Buffer) error
}

//Data 基本的data s数据类型
type Data interface {
	Info
	GetChoice() choice.Choice
}

//VisibleString  ACLLSTING
type VisibleString struct {
	Len  byte
	Data []byte
}

// GetValue implements Data
func (*VisibleString) GetValue() interface{} {
	panic("unimplemented")
}

func (sf VisibleString) Encode(bf *bytes.Buffer) error {
	if sf.Len != 0 {
		_ = util.Write(bf, sf.Len)
	}
	return util.Write(bf, sf.Data)
}
func (sf VisibleString) GetLen() int {
	return len(sf.Data)
}
func (sf VisibleString) GetChoice() choice.Choice {
	return choice.VisibleString
}
func (sf VisibleString) GetString() string {
	return string(sf.Data)
}

//DecodeVisibleString 从字节码中读取长度 一个字节表示长度
func DecodeVisibleString(bf *bytes.Buffer) (*VisibleString, error) {
	var stringLen byte
	var err error
	err = util.Read(bf, &stringLen)
	if err != nil {
		return nil, err
	}
	data := make([]byte, stringLen)
	err = util.Read(bf, data)
	if err != nil {
		return nil, err
	}
	return &VisibleString{Len: stringLen, Data: data}, err
}

//NewVisibleString  len= 0 时写入的长度为 不写入长度 否则写入长度
func NewVisibleString(data []byte, l byte) *VisibleString {
	if len(data) != int(l) {
		panic(" incorrect len (data len must == l )")
	}
	return &VisibleString{Len: l, Data: data}
}
func DecodeVisibleStringWithFixLen(bf *bytes.Buffer, len byte) (*VisibleString, error) {
	if len <= 0 {
		return nil, fmt.Errorf("len cant be 0")
	}
	data := make([]byte, len)
	err := util.Read(bf, data)
	if err != nil {
		return nil, err
	}
	return &VisibleString{Len: len, Data: data}, nil
}

type OctetString struct {
	Len  byte
	Data []byte
}

// GetValue implements Data
func (o *OctetString) GetValue() interface{} {
	return o.Data
}

func (sf OctetString) Encode(bf *bytes.Buffer) error {
	var err error
	if sf.Len != 0 {
		err = util.Write(bf, sf.Len)
		if err != nil {
			return err
		}
	}
	return util.Write(bf, sf.Data)
}
func (sf OctetString) GetLen() int {
	if sf.Len != 0 {
		return len(sf.Data) + 1
	}
	return len(sf.Data)
}
func (sf OctetString) GetChoice() choice.Choice {
	return choice.OctetString
}
func NewOctetStringFixLen(data []byte) *OctetString {
	return &OctetString{Len: 0, Data: data}
}

func NewBitStringFixLen(data []byte) *BitString {
	return &BitString{Len: 0, Data: data}
}
func NewOctetString(data []byte) *OctetString {
	return &OctetString{byte(len(data)), data}
}

//DecodeOctetString 解码 OctetSting 会读取第一个字节为长度域
func DecodeOctetString(bf *bytes.Buffer) (*OctetString, error) {
	var err error
	var stringLen byte
	err = util.Read(bf, &stringLen)
	if err != nil {
		return nil, err
	}
	data := make([]byte, stringLen)
	err = util.Read(bf, &data)
	if err != nil {
		return nil, err
	}

	return &OctetString{Len: stringLen, Data: data}, nil
}

//DecodeOctetStingWithFixLen 读取给定长度的OctetString 不会读取长度域
func DecodeOctetStingWithFixLen(bf *bytes.Buffer, strLen byte) (*OctetString, error) {
	data := make([]byte, strLen)
	err := util.Read(bf, data)
	if err != nil {
		return nil, err
	}
	return &OctetString{Len: strLen, Data: data}, nil
}

type BitString struct {
	Len  byte
	Data []byte
}

// GetValue implements Data
func (*BitString) GetValue() interface{} {
	panic("unimplemented")
}

func (b BitString) GetLen() int {
	return len(b.Data)
}

func (b BitString) Encode(bf *bytes.Buffer) error {
	var err error
	if b.Len != 0 {
		err = util.Write(bf, b.Len)
		if err != nil {
			return err
		}
	}
	return util.Write(bf, b.Data)
}

func (b BitString) GetChoice() choice.Choice {
	return choice.BitString
}

//DecodeBitString 解码 OctetSting 会读取第一个字节为长度域
func DecodeBitString(bf *bytes.Buffer) (*BitString, error) {
	var err error
	var stringLen byte
	err = util.Read(bf, stringLen)
	if err != nil {
		return nil, err
	}
	data := make([]byte, stringLen)
	err = util.Read(bf, data)
	if err != nil {
		return nil, err
	}

	return &BitString{Len: stringLen, Data: data}, nil
}

//DecodeBitStringWithFixLen 读取给定长度的OctetString 不会读取长度域
func DecodeBitStringWithFixLen(bf *bytes.Buffer, strLen byte) (*BitString, error) {
	data := make([]byte, strLen)
	err := util.Read(bf, data)
	if err != nil {
		return nil, err
	}
	return &BitString{Len: strLen, Data: data}, nil
}

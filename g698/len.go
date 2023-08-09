package g698

import (
	"bytes"
	"encoding/binary"
	"trcb/g698/util"
)

//KB 需要提醒的是这是对应位数
const KB = 14

//Len 698长度域 两个字节
type Len struct {
	Data uint16
}

func NewLen(actLen int, kb bool) *Len {
	var data uint16
	if kb || actLen > 16383 {
		SetStateUin16(&data, 1<<KB)
		SetStateUin16(&data, uint16(actLen))
	} else {
		data = uint16(actLen)
	}
	return &Len{Data: data}
}
func (sf Len) GetFrameLen() uint16 {
	if IsStateUin16(sf.Data, KB) {
		sf.Data &= 0x3fff
		return sf.Data * 1000
	}
	return sf.Data & 0x3fff
}
func DecodeLen(buffer *bytes.Buffer) (*Len, error) {
	var data uint16
	err := util.Read(buffer, &data)
	if err != nil {
		return nil, err
	}
	return &Len{Data: data}, nil
}
func (sf Len) GetLen() int {
	return 2
}
func (sf Len) Encode(buffer *bytes.Buffer) error {
	return binary.Write(buffer, binary.LittleEndian, sf.Data)
}

package g698

import (
	"bytes"
	"trcb/g698/util"
	"log"
)

type direction byte

type Fun byte

const (
	ControlReserved1 Fun = iota
	ControlLink
	ControlReserved2
	ControlUserData
	ControlReserved3
	ControlReserved4
	ControlReserved6
	ControlReserved7
)

const (
	S2dResp direction = 0b00_00_00_00
	DReq    direction = 0b01_00_00_00
	SReq    direction = 0b10_00_00_00
	D2sResp direction = 0b11_00_00_00
	HasNex  byte      = 0b00_10_00_00
)

//Control todo Control构造函数
type Control struct {
	Direction direction
	HasNext   bool
	Sc        bool
	Fun       Fun
	data      byte
}

func NewControl(direction direction, next bool, fun Fun) *Control {
	var data byte
	data = data | byte(direction)
	if next {
		data = data | HasNex
	}
	data = data | byte(fun)
	return &Control{data: data}
}
func NewControlValue(data byte) *Control {
	return &Control{data: data}
}
func (sf Control) ChangeDirection(direction direction) *Control {
	return &Control{data: sf.data | byte(direction)}
}
func (sf *Control) Encode(buffer *bytes.Buffer) error {
	return buffer.WriteByte(sf.data)
}
func (sf *Control) GetLen() int {
	return 1
}
func DecodeControl(buffer *bytes.Buffer) (*Control, error) {
	var data byte
	err := util.Read(buffer, &data)
	if err != nil {
		log.Printf("decode Control err :%s", err.Error())
		return nil, err
	}
	dir := data >> 5
	hasNext := IsStateUin8(data, 5)
	sc := IsStateUin8(data, 3)
	fun := data & 7
	return &Control{direction(dir << 5), hasNext, sc, Fun(fun), data}, nil
}

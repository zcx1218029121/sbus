package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

//NullData 空null 数据类型

var _ Data = (*NullData)(nil)

type NullData struct {
	Choice choice.Choice
}

func (n NullData) GetLen() int {
	return 1
}

func (n NullData) Encode(buffer *bytes.Buffer) error {
	return util.Write(buffer, n.Choice)
}

func (n NullData) GetChoice() choice.Choice {
	return choice.NULL
}

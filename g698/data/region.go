package data

import "bytes"

type Interval byte

const (
	//CO 前闭后开
	CO Interval = iota
	//OC 前开后闭
	OC
	//CC 前闭后闭
	CC
	//OO 前开后开
	OO
)

type Region struct {
	interval Interval
	start    Data
	End      Data
}

func (sf Region) Encode(buffer *bytes.Buffer) error {
	var err error

	err = buffer.WriteByte(byte(sf.interval))
	if err != nil {
		return err
	}
	err = sf.start.Encode(buffer)
	if err != nil {
		return err
	}
	err = sf.End.Encode(buffer)
	if err != nil {
		return err
	}
	return err
}
func (sf Region) GetLen() int {
	return 1 + sf.start.GetLen() + sf.End.GetLen()
}

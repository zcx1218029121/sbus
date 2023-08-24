package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

type Number interface {
	float64 | float32 | int16 | int32 | uint16 | uint32 | int64 | uint64
}

func main() {
	bf := bytes.NewBuffer(write((uint16(1))))
	fmt.Printf("%.2f", read[uint16](bf, binary.BigEndian))
}

/*
000001 - 065535 Coil
100001 - 165535 Input
300001 - 365535 Input Register
400001 - 465535 Holding Register
*/

func write(a any) []byte {
	bf := bytes.NewBuffer(make([]byte, 0))
	binary.Write(bf, binary.BigEndian, a)
	return bf.Bytes()
}

// 读取点位
func read[T Number](bf *bytes.Buffer, order binary.ByteOrder) float64 {
	var data T
	binary.Read(bf, order, &data)
	return float64(data)
}

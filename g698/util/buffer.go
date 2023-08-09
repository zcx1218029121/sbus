package util

import (
	"bytes"
	"encoding/binary"
)

// Write 写数据统一入口
func Write(buffer *bytes.Buffer, data interface{}) error {
	return binary.Write(buffer, binary.BigEndian, data)
}

// Read 读数据统一入口
func Read(buffer *bytes.Buffer, data interface{}) error {
	return binary.Read(buffer, binary.BigEndian, data)
}

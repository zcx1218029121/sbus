package mb

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"
	"trcb"
)

const (
	min = minCoil
	max = maxHoldingRegister
)
const sLen = "len"

// modbus 点位
type modbusPoint struct {
	order binary.ByteOrder
	trcb.Point
	salveId int64
	offset  int64
	fun     int
	Ident   Ident
	// 只有 特殊写入的时候才会有值
	wfun int
}

func (p *modbusPoint) quantitySize() int {

	switch p.Type {
	case trcb.Uint16, trcb.Int16:
		return 1
	case trcb.Uint32, trcb.Int32, trcb.Float32:
		return 2
	case trcb.Hex, trcb.Str, trcb.Arry:
		quantity := 24
		if strlen, ok := p.Meta[sLen]; ok {
			rawlen, err := strconv.ParseInt(strlen, 10, 64)
			if err == nil {
				quantity = int(rawlen) / 2
			}
		}
		return quantity
	default:
		return 4
	}
}

/**
/**
Int16 Type = iota
Uint16
Int32
Uint32
Float32
Float64
Int64
Uint64
)**/
func (p *modbusPoint) ParseValue(bf *bytes.Buffer) {
	switch p.Type {
	case trcb.Uint16:
		p.Value = read[uint16](bf, p.order) * p.Rate
	case trcb.Int16:
		p.Value = read[int16](bf, p.order) * p.Rate
	case trcb.Int32:
		p.Value = read[int32](bf, p.order) * p.Rate
	case trcb.Uint32:
		p.Value = read[uint32](bf, p.order) * p.Rate
	case trcb.Float32:
		p.Value = read[float32](bf, p.order) * p.Rate
	case trcb.Float64:
		p.Value = read[float64](bf, p.order) * p.Rate
	case trcb.Int64:
		p.Value = read[int64](bf, p.order) * p.Rate
	case trcb.Uint64:
		p.Value = read[uint64](bf, p.order) * p.Rate

	}

}

/*
000001 - 065535 Coil
100001 - 165535 Input
300001 - 365535 Input Register
400001 - 465535 Holding Register
*/
//2!300001!B!16
func newModbusPoint(p trcb.Point) *modbusPoint {
	meta := strings.Split(p.Address, "!")
	if len(meta) < 2 {
		return nil
	}
	// 处理数据的大小端
	var order binary.ByteOrder = binary.BigEndian
	if len(meta) >= 2 {
		if meta[2] == "B" {
			order = binary.BigEndian
		} else {
			order = binary.LittleEndian
		}
	}
	var err error
	var wfun int64 = 0
	if len(meta) == 4 {
		wfun, err = strconv.ParseInt(meta[3], 10, 64)
		if err != nil {
			return nil
		}
	}

	sid, err := strconv.ParseInt(meta[0], 10, 64)
	if err != nil {
		return nil
	}
	rawAddress, err := strconv.ParseInt(meta[1], 10, 64)
	if err != nil {
		return nil
	}
	fun, offset := address2Funoffset(rawAddress)
	return &modbusPoint{
		order:   order,
		Point:   p,
		salveId: sid,
		fun:     fun,
		offset:  offset,
		Ident:   Ident{slaveId: byte(sid), fun: byte(fun)},
		wfun:    int(wfun),
	}
}
func (p *modbusPoint) getIdent() Ident {
	return p.Ident
}

// 转换地址为功能码和address
func address2Funoffset(address int64) (fun int, offset int64) {
	if address < min || address > max {
		return 0, 0
	}
	if address <= maxCoil {
		return FuncCodeReadCoils, address - minCoil
	}
	if address >= minInput && address <= maxInput {
		return FuncCodeReadDiscreteInputs, address - minInput
	}
	if address >= minInputRegister && address <= maxInputRegister {
		return FuncCodeReadInputRegisters, address - minInputRegister
	}
	if address >= minHoldingRegister && address <= maxHoldingRegister {
		return FuncCodeReadHoldingRegisters, address - minHoldingRegister
	}
	return 0, 0
}

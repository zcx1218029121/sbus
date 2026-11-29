package core

import (
	"fmt"
	"time"
	"trcb"
	"trcb/conf"

	"github.com/tarm/serial"
)

// BuildDevice 构建单个通道的设备（串口或网口）。
//
// 与 BuildDevices 的区别：协议不支持时返回 error 而不是 panic。
// 通道配置支持热更新，运行时不能因为写错一个协议名就把进程打挂。
func BuildDevice(id string, dc conf.Device) (trcb.Device, error) {
	builder, ok := trcb.GetBuilder(dc.P)
	if !ok {
		return nil, fmt.Errorf("不支持的协议 %q（通道 %s）", dc.P, id)
	}

	var parity serial.Parity
	switch dc.Rtu.Parity {
	case "N":
		parity = serial.ParityNone
	case "E":
		parity = serial.ParityEven
	case "O":
		parity = serial.ParityOdd
	case "M":
		parity = serial.ParityMark
	case "S":
		parity = serial.ParitySpace
	}

	rtu := serial.Config{
		Name:     dc.Rtu.Name,
		Baud:     dc.Rtu.Baud,
		Size:     dc.Rtu.Size,
		StopBits: serial.StopBits(dc.Rtu.StopBits),
		Parity:   parity,
	}

	delay := dc.Delay
	if delay == 0 {
		delay = trcb.DefaultDelay
	}

	timeout := trcb.DefaultReadWait
	if dc.TimeOut != 0 {
		timeout = time.Duration(dc.TimeOut) * time.Second
	}

	return builder(id, trcb.DialerContext{
		Address: dc.Address,
		Rtu:     rtu,
		Delay:   int64(delay),
		Timeout: timeout,
	}), nil
}

// BuildDevices 批量构建通道设备。启动期使用，协议不支持直接 panic。
func BuildDevices(cfg map[string]conf.Device) trcb.Devices {
	ds := trcb.NewDevices()
	for id, dc := range cfg {
		d, err := BuildDevice(id, dc)
		if err != nil {
			panic(err)
		}
		ds.Add(d)
	}
	return ds
}

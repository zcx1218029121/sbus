package core

import (
	"fmt"
	"time"
	"trcb"
	"trcb/conf"

	"github.com/tarm/serial"
)

func BuildDevices(conf map[string]conf.Device) trcb.Devices {
	ds := trcb.NewDevices()
	for k, confdev := range conf {
		if builder, ok := trcb.GetBuilder(confdev.P); !ok {
			panic(fmt.Sprintf("不支持的协议 %s ", confdev.P))
		} else {
			var p serial.Parity
			switch confdev.Rtu.Parity {
			case "N":
				p = serial.ParityNone
			case "E":
				p = serial.ParityEven
			case "O":
				p = serial.ParityOdd
			case "M":
				p = serial.ParityMark
			case "S":
				p = serial.ParitySpace
			}

			conf := serial.Config{
				Name:     confdev.Rtu.Name,
				Baud:     confdev.Rtu.Baud,
				Size:     confdev.Rtu.Size,
				StopBits: serial.StopBits(confdev.Rtu.StopBits),
				Parity:   p,
			}

			delay := confdev.Delay
			if delay == 0 {
				delay = trcb.DefaultDelay
			}
			timeout := confdev.TimeOut
			if timeout == 0 {
				ds.Add(builder(k, trcb.DialerContext{
					Address: confdev.Address,
					Rtu:     conf,
					Delay:   int64(delay),
					Timeout: trcb.DefaultReadWait,
				}))
			} else {
				ds.Add(builder(k, trcb.DialerContext{
					Address: confdev.Address,
					Rtu:     conf,
					Delay:   int64(delay),
					Timeout: time.Duration(timeout) * time.Second,
				}))
			}

		}
	}
	return ds
}

package core

import (
	"fmt"
	"trcb"
	"trcb/conf"
)

func BuildDevices(conf map[string]conf.Device) trcb.Devices {
	ds := trcb.NewDevices()
	for k, confdev := range conf {
		if builder, ok := trcb.GetBuilder(confdev.P); !ok {
			panic(fmt.Sprintf("不支持的协议 %s ", confdev.P))
		} else {
			ds.Add(builder(k, confdev.Address))
		}
	}
	return ds
}

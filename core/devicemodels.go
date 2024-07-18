package core

import (
	"trcb"
	"trcb/model"
)

func BuildDeviceModels(initmode int, md map[string]trcb.Model, store trcb.StatusStorage, devices trcb.Devices, params model.ParamModel) trcb.DeviceModels {
	ds := trcb.NewDeviceModels()
	for k, m := range md {
		m.ID = k
		if dev, ok := devices.Get(m.Device); ok {
			dm := trcb.NewDeviceModel(dev, m, store, params)
			// 0 纯手动  1 手动加自动 2 纯自动
			if initmode > 0 {
				dm.InitDefault()
			}
			go dm.ReadLoop()
			ds.Add(dm)
		}
	}
	return ds
}

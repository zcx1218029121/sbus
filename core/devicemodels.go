package core

import (
	"trcb"
)

func BuildDeviceModels(md map[string]trcb.Model, store trcb.StatusStorage, devices trcb.Devices) trcb.DeviceModels {
	ds := trcb.NewDeviceModels()
	for k, m := range md {
		m.ID = k
		if dev, ok := devices.Get(m.Device); ok {
			dm := trcb.NewDeviceModel(dev, m, store)
			go dm.InitDefault()
			go dm.ReadLoop()
			ds.Add(dm)
		}
	}
	return ds
}

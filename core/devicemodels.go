package core

import (
	"trcb"
	"trcb/internal"
	"trcb/model"
)

// BuildDeviceModel 构建单个采集任务。
//
// 刻意不启动 ReadLoop：由调用方决定何时 go dm.ReadLoop()。
// 配置热更新时需要在关闭旧任务后重建，构建与启动分开更可控。
func BuildDeviceModel(m trcb.Model, store trcb.StatusStorage, devices trcb.Devices, params model.ParamModel) (trcb.DeviceModel, bool) {
	dev, ok := devices.Get(m.Device)
	if !ok || dev == nil {
		return nil, false
	}
	return internal.NewDeviceModel(dev, m, store, params), true
}

// BuildDeviceModels 批量构建并启动全部采集任务。
func BuildDeviceModels(initmode int, md map[string]trcb.Model, store trcb.StatusStorage, devices trcb.Devices, params model.ParamModel) trcb.DeviceModels {
	ds := internal.NewDeviceModels()
	for k, m := range md {
		m.ID = k

		dm, ok := BuildDeviceModel(m, store, devices, params)
		if !ok {
			continue
		}
		// 0 纯手动  1 手动加自动 2 纯自动
		if initmode > 0 {
			dm.InitDefault()
		}
		go dm.ReadLoop()
		ds.Add(dm)
	}
	return ds
}

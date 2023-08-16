package p645

import (
	"sync"
	"trcb"
)

var _ trcb.Device = (*Device)(nil)

// 645 驱动
type Device struct {
	sync.Mutex
	// tcp 连接
	trcb.Client
	// 设备模型  引用
	Model trcb.Model
	// 点位的
	pointMap map[string]trcb.Point
}

// SetStatsStorage implements trcb.Device.
func (*Device) SetStatsStorage(trcb.StatsStorage) {
	panic("unimplemented")
}

// Push implements trcb.Device.
func (*Device) Push(*trcb.LogicFrame) (*trcb.LogicFrame, error) {
	panic("unimplemented")
}

// ReadLoop implements trcb.Device.
func (*Device) ReadLoop() error {
	panic("unimplemented")
}

package p645

import (
	"sync"
	"time"
	"trcb"
	"trcb/logger"
)

var _ trcb.Device = (*Device)(nil)
var log = logger.WithField("🚀", "645-2007")
var _ trcb.Device = (*Device)(nil)

// 645 驱动
type Device struct {
	sync.Mutex
	trcb.Client
}

// Push implements trcb.Device.
func (d *Device) Push(f *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	// 串口 睡眠时间 
	// 不抱着锁睡
	time.Sleep(100 * time.Millisecond)
	d.Lock()
	defer d.Unlock()
	switch f.Cmd {
	case trcb.Write:
		return d.doWrite(f)
	default:
		return d.doRead(f)
	}
}
func (d *Device) doRead(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	panic("unimplemented")
}
func (d *Device) doWrite(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	panic("unimplemented")
}

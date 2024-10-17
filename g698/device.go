package g698

import "trcb"

var _ trcb.Device = (*Device)(nil)

type Device struct {
	trcb.Client
	id string
}

func (d *Device) SetInterval(delay uint64) {

}

// ID implements trcb.Device.
func (d *Device) ID() string {
	return d.id

}

// Push implements trcb.Device.
func (*Device) Push(*trcb.LogicFrame) (*trcb.LogicFrame, error) {
	panic("unimplemented")
}

package g13762

import "trcb"

var _ trcb.Device = (*Device)(nil)

type Device struct {
	trcb.Client
	id  string
	ctx trcb.DialerContext
}

// Close implements trcb.Device.
func (d *Device) Close() {
	d.Client.Close()
}
func (d *Device) SetInterval(delay uint64) {
	d.ctx.Delay = int64(delay)
}

// GetState implements trcb.Device.
func (d *Device) GetState() int32 {
	return d.Client.GetState()
}

// ID implements trcb.Device.
func (d *Device) ID() string {
	return d.id
}

// Push implements trcb.Device.
func (*Device) Push(*trcb.LogicFrame) (*trcb.LogicFrame, error) {

	panic("unimplemented")
}

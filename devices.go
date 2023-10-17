package trcb

import "sync"

var _ Devices = (*devicesImpl)(nil)

type DevicesBuilder func(id string, ctx DialerContext) Device

var builders = make(map[string]DevicesBuilder)

func Registration(key string, bulder DevicesBuilder) {
	builders[key] = bulder
}
func GetBuilder(key string) (DevicesBuilder, bool) {
	if b, ok := builders[key]; ok {
		return b, true
	} else {
		return nil, false
	}
}
func Supportprotocols() []string {
	result := make([]string, 0)
	for k := range builders {
		result = append(result, k)
	}
	return result

}

type Devices interface {
	Add(d Device)
	Remove(id string)
	Get(id string) (d Device, ok bool)
	All() []Device
}
type devicesImpl struct {
	sync.Map
}

func NewDevices() Devices {
	return &devicesImpl{}
}

// Add implements Devices.
func (ds *devicesImpl) Add(d Device) {
	ds.Store(d.ID(), d)
}

// All implements Devices.
func (ds *devicesImpl) All() []Device {
	panic("unimplemented")
}

// Get implements Devices.
func (ds *devicesImpl) Get(id string) (d Device, ok bool) {
	if d, ok := ds.Load(id); ok {
		return d.(Device), true
	} else {
		return nil, false
	}
}

// Remove implements Devices.
func (ds *devicesImpl) Remove(id string) {
	panic("unimplemented")
}

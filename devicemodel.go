package trcb

import (
	"sync"
	"time"
)

var _ DeviceModel = (*deviceModel)(nil)
var _ DeviceModels = (*deviceModels)(nil)

type DeviceModels interface {
	Add(dm DeviceModel)
	Remove(id string)
	Get(id string) (dm DeviceModel, ok bool)
}

func NewDeviceModels() DeviceModels {
	return &deviceModels{}
}

type deviceModels struct {
	sync.Map
}

// Add implements DeviceModels.
func (d *deviceModels) Add(dm DeviceModel) {
	d.Store(dm.ServiceID(), dm)
}

// Get implements DeviceModels.
func (d *deviceModels) Get(id string) (dm DeviceModel, ok bool) {
	if id == "" {
		return nil, false
	}
	if dm, ok := d.Load(id); ok {
		return dm.(DeviceModel), ok
	} else {
		return nil, false
	}
}

// Remove implements DeviceModels.
func (*deviceModels) Remove(id string) {

}

// 驱动模型抽象
// 1. 管理采集循环
// 2. 同步推送到 状态管理器
type deviceModel struct {
	Device
	Model
	StatsStorage
	pointMap map[string]Point
}

// GetMeta implements DeviceModel.
func (d *deviceModel) GetMeta() map[string]string {
	return d.Meta
}

// ServiceID implements DeviceModel.
func (d *deviceModel) ServiceID() string {
	return d.Model.ID
}

// ServiceName implements DeviceModel.
func (d *deviceModel) ServiceName() string {
	return d.Model.Name
}

// 直接写入 LogicFrame
func (d *deviceModel) Write(wf *LogicFrame) (*LogicFrame, error) {
	// 拦截 LogicFrame 为Id 写入物模型的id 如果id不存在 则不拦截
	// 目的是给予 业务侧 写入和读取 没有在总线定义的数据
	for i := 0; i < len(wf.Points); i++ {
		if wf.Points[i].ID != "" {
			if md, ok := d.pointMap[wf.Points[i].ID]; ok {
				wf.Points[i].Address = md.Address
				wf.Points[i].Rate = md.Rate
				wf.Points[i].Name = md.Name
				wf.Points[i].Symbol = md.Symbol
			}
		}
	}

	return d.Push(wf)
}

// 采集循环  向驱动发送所有点的采集请求
func (d *deviceModel) ReadLoop() error {
	for {
		// 采集等待时间
		time.Sleep(time.Duration(d.Interval) * time.Millisecond)
		resp, err := d.Push(&LogicFrame{Cmd: Read, Points: d.Points})
		if err != nil {
			continue
		}
		d.Set(&Model{ID: d.ID, Name: d.Name, Points: resp.Points})
	}

}

func NewDeviceModel(dev Device, model Model, store StatsStorage) DeviceModel {
	pm := make(map[string]Point)
	for _, p := range model.Points {
		pm[p.ID] = p
	}
	return &deviceModel{Device: dev, Model: model, StatsStorage: store, pointMap: pm}
}

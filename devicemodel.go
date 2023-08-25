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
	All() []DeviceModel
}

func NewDeviceModels() DeviceModels {
	return &deviceModels{}
}

type deviceModels struct {
	sync.Map
}

// All implements DeviceModels.
func (d *deviceModels) All() []DeviceModel {
	result := make([]DeviceModel, 0)
	d.Range(func(key, value interface{}) bool {
		result = append(result, value.(DeviceModel))
		return true
	})
	return result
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
	StatusStorage
	pointMap map[string]Point
}

// ReadAll implements DeviceModel.
func (d *deviceModel) ReadAll() (*LogicFrame, error) {
	reqPoints := make([]Point, 0)
	for _, p := range d.Points {
		if p.Act != CanWrite {
			reqPoints = append(reqPoints, p)
		}
	}
	return d.Push(&LogicFrame{Cmd: Read, Meta: d.Meta, Points: reqPoints})
}

// ID implements DeviceModel.
func (d *deviceModel) ID() string {
	return d.Device.ID()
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

// 拦截请求 构建一个新的
func (d *deviceModel) Write(wf *LogicFrame) (*LogicFrame, error) {
	req := &LogicFrame{}

	if wf.Meta == nil {
		wf.Meta = Meta{}
	}
	for k, v := range d.Meta {
		// 允许业务侧覆盖这个  Meta
		if _, ok := wf.Meta[k]; !ok {
			wf.Meta[k] = v
		}
	}

	reqPoint := make([]Point, 0)
	// 拦截 LogicFrame 为Id 写入物模型的id 如果id不存在 则不拦截
	for i := 0; i < len(wf.Points); i++ {
		if wf.Points[i].ID != "" {
			cmd := wf.Cmd

			if md, ok := d.pointMap[wf.Points[i].ID]; ok {
				if cmd == Read {
					// 读命令拦截只写的
					if md.Act == CanWrite {
						continue
					}
				}

				if cmd == Write {
					// 写命令拦截只读的
					if md.Act == CanRead {
						continue
					}
				}

				wf.Points[i].Address = md.Address
				wf.Points[i].Rate = md.Rate
				wf.Points[i].Name = md.Name
				wf.Points[i].Symbol = md.Symbol
				wf.Points[i].Act = md.Act
				wf.Points[i].Type = md.Type
			}
			reqPoint = append(reqPoint, wf.Points...)
		}
	}
	req.Cmd = wf.Cmd
	req.Meta = wf.Meta
	req.PayLoad = wf.PayLoad
	req.Points = reqPoint
	return d.Push(req)
}

// 采集循环  向驱动发送所有点的采集请求
func (d *deviceModel) ReadLoop() error {
	// 如果驱动内没有 任何点位 为了避免空转 直接结束
	if len(d.Points) == 0 {
		return nil
	}
	for {
		// 采集等待时间
		time.Sleep(time.Duration(d.Interval) * time.Millisecond)
		resp, err := d.ReadAll()
		if err != nil {
			continue
		}
		var stats int32 = 0
		if len(resp.Points) > 0 {
			stats = 1
		}
		d.Set(&Model{ID: d.Model.ID, Meta: d.Meta, Name: d.Name, Points: resp.Points, Status: stats})
	}

}

func NewDeviceModel(dev Device, model Model, store StatusStorage) DeviceModel {
	pm := make(map[string]Point)
	for _, p := range model.Points {
		pm[p.ID] = p
	}
	return &deviceModel{Device: dev, Model: model, StatusStorage: store, pointMap: pm}
}

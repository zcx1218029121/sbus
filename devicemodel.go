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
func (d *deviceModels) Remove(id string) {
	d.Delete(id)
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

// initDefault implements DeviceModel.
func (d *deviceModel) InitDefault() {
	initPoint := make([]Point, 0)
	for _, p := range d.Model.Points {
		// 因为 0 值在写入的时候依然是一个有效的值 所以即使是0值依然需要写入
		// if p.Default == 0 {
		// 	continue
		// }
		// 是否跳过初始化
		if p.Skip {
			continue
		}
		p.Value = p.Default
		initPoint = append(initPoint, p)
	}

	d.Write(&LogicFrame{Cmd: Write, Points: initPoint})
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

	nopassPoint := make([]Point, 0)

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
						wf.Points[i].StrValue = "no permissions"
						nopassPoint = append(nopassPoint, wf.Points[i])
						continue
					}
				}
				if cmd == Write {
					// 写命令拦截只读的
					if md.Act == CanRead {
						wf.Points[i].StrValue = "no permissions"
						nopassPoint = append(nopassPoint, wf.Points[i])
						continue
					}
					// 不加限制
					if md.Max == 0 && md.Min == 0 {
						// noting to do
					} else {
						// 边界检查
						if md.Max < wf.Points[i].Value {
							wf.Points[i].StrValue = "over max value"
							nopassPoint = append(nopassPoint, wf.Points[i])
							continue
						}
						if md.Min > wf.Points[i].Value {
							wf.Points[i].StrValue = "Is less than the minimum "
							nopassPoint = append(nopassPoint, wf.Points[i])
							continue
						}
					}

				}

				wf.Points[i].Address = md.Address
				wf.Points[i].Rate = md.Rate
				wf.Points[i].Name = md.Name
				wf.Points[i].Symbol = md.Symbol
				wf.Points[i].Act = md.Act
				wf.Points[i].Type = md.Type
				wf.Points[i].Max = md.Max
				wf.Points[i].Min = md.Min
			}
			reqPoint = append(reqPoint, wf.Points...)
		}
	}
	req.Cmd = wf.Cmd
	req.Meta = wf.Meta
	req.PayLoad = wf.PayLoad
	req.Points = reqPoint
	// 拦截返回响应码 对 权限不够大小超限的点位进行拦截
	resp, err := d.Push(req)
	if err != nil {
		return nil, err
	}
	resp.Points = append(resp.Points, nopassPoint...)

	return resp, nil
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
		if len(resp.Points) == 0 {
			continue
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

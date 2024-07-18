package trcb

import (
	"strconv"
	"sync"
	"time"
	"trcb/model"

	lua "github.com/yuin/gopher-lua"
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
	Params   model.ParamModel
	pointMap map[string]Point
}

// initDefault implements DeviceModel.
func (d *deviceModel) InitDefault() {
	initPoint := make([]Point, 0)
	for _, p := range d.Model.Points {
		p.Value = p.Default
		if p.Default == 0 {
			if p.Must {
				initPoint = append(initPoint, p)
			} else {
				// 不初始化0值
				continue
			}
		}
		initPoint = append(initPoint, p)
	}
	d.Push(&LogicFrame{Cmd: Write, Points: initPoint})
}

// ReadAll implements DeviceModel.
func (d *deviceModel) ReadAll() (*LogicFrame, error) {
	reqPoints := make([]Point, 0)
	for _, p := range d.Points {
		if p.Act != CanWrite {
			if p.Ca == "" {
				// 虚拟点位 不传给 驱动
				reqPoints = append(reqPoints, p)
			}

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

// 拦截请求 构建一个新的.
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
		}
	}
	for _, p := range wf.Points {
		if p.Address != "" {
			reqPoint = append(reqPoint, p)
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
		func(d *deviceModel) {
			l := lua.NewState()
			defer l.Close()
			// 采集等待时间
			time.Sleep(time.Duration(d.Interval) * time.Millisecond)
			resp, err := d.ReadAll()
			if err != nil {
				return
			}
			var stats int32 = 0
			if len(resp.Points) > 0 {
				stats = 1
			}
			if len(resp.Points) == 0 {
				return
			}
			d.InitializeLua(l, resp.Points)
			for _, p := range d.Points {
				if p.Ca != "" {
					err = l.DoString(p.Ca)
					if err != nil {
						p.StrValue = err.Error()
						resp.Points = append(resp.Points, p)
						continue
					}
					floatvar, err := strconv.ParseFloat(l.Get(-1).String(), 64)
					if err != nil {
						p.StrValue = err.Error()
						resp.Points = append(resp.Points, p)
					} else {
						p.Value = floatvar
						resp.Points = append(resp.Points, p)
					}
				}
			}
			d.Set(&Model{ID: d.Model.ID, Meta: d.Meta, Name: d.Name, Points: resp.Points, Status: stats})
		}(d)
	}
}

func NewDeviceModel(dev Device, model Model, store StatusStorage, params model.ParamModel) DeviceModel {
	pm := make(map[string]Point)
	for _, p := range model.Points {
		pm[p.ID] = p
	}
	return &deviceModel{Device: dev, Model: model, StatusStorage: store, pointMap: pm, Params: params}
}
func (d *deviceModel) InitializeLua(l *lua.LState, ps []Point) {
	modelSnap := l.NewTable()
	modelSnap.RawSet(lua.LString("id"), lua.LString(d.Model.ID))
	modelSnap.RawSet(lua.LString("name"), lua.LString(d.Model.Name))
	for _, p := range ps {
		modelSnap.RawSet(lua.LString(p.Name), lua.LNumber(p.Value))
		modelSnap.RawSet(lua.LString(p.ID), lua.LNumber(p.Value))
	}
	//按位与函数
	andFun := l.NewFunction(func(l *lua.LState) int {
		resuVal := l.CheckNumber(1)
		fixd := l.CheckNumber(2)
		result := (int64(resuVal) & int64(fixd))
		l.Push(lua.LNumber(result))
		return 1
	})
	get := l.NewFunction(func(l *lua.LState) int {
		id := l.CheckString(1)
		_, err := d.Params.GetParam(id)
		if err != nil {
			l.Push(lua.LNumber(0))
			return 1
		}
		l.Push(lua.LNumber(1))
		return 1
	})

	l.SetGlobal("AndFun", andFun)
	l.SetGlobal("dm", modelSnap)
	l.SetGlobal("get", get)
}

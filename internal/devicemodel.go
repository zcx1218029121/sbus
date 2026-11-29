package internal

import (
	"encoding/json"
	"math"
	"strconv"
	"sync"
	"time"
	"trcb"
	"trcb/global"
	"trcb/internal/vm"
	"trcb/model"

	lua "github.com/yuin/gopher-lua"
)

const Request = "local resp = require(\"resp\") local json = require(\"json\") local ctx = require(\"context\")  "

var _ trcb.DeviceModel = (*deviceModel)(nil)
var _ trcb.DeviceModels = (*deviceModels)(nil)

func NewDeviceModels() trcb.DeviceModels {
	return &deviceModels{}
}

type deviceModels struct {
	sync.Map
}

// All implements DeviceModels.
func (d *deviceModels) All() []trcb.DeviceModel {
	result := make([]trcb.DeviceModel, 0)
	d.Range(func(key, value interface{}) bool {
		result = append(result, value.(trcb.DeviceModel))
		return true
	})
	return result
}

// Add implements DeviceModels.
func (d *deviceModels) Add(dm trcb.DeviceModel) {
	d.Store(dm.ServiceID(), dm)
}

// Get implements DeviceModels.
func (d *deviceModels) Get(id string) (dm trcb.DeviceModel, ok bool) {
	if id == "" {
		return nil, false
	}
	if dm, ok := d.Load(id); ok {
		return dm.(trcb.DeviceModel), ok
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
	Run bool
	trcb.Device
	trcb.Model
	trcb.StatusStorage
	Params   model.ParamModel
	pointMap map[string]trcb.Point
	// 慢点位表 避免部分采集点位超时导致 采集速度过慢
	slowPoint map[string]*trcb.PointWapper
	// 采集数据的影子
	shadows sync.Map
}

func (d *deviceModel) Shutdown() error {
	d.Run = false
	return nil
}

// initDefault implements DeviceModel.
func (d *deviceModel) InitDefault() {
	initPoint := make([]trcb.Point, 0)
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
	d.Push(&trcb.LogicFrame{Cmd: trcb.Write, Points: initPoint})
}

// ReadAll implements DeviceModel.
func (d *deviceModel) ReadAll() (*trcb.LogicFrame, error) {

	reqPoints := make([]trcb.Point, 0)
	for _, p := range d.Points {
		if p.Act != trcb.CanWrite {
			pw, ok := d.slowPoint[p.ID]
			if p.Ca == "" {
				if !ok {
					reqPoints = append(reqPoints, p)
				} else {
					// 慢点位 也到了采集的时间
					if pw.NextUpdateTime-time.Now().UnixMilli() < 0 {
						reqPoints = append(reqPoints, p)
					}
				}

			}

		}
	}
	return d.Push(&trcb.LogicFrame{Cmd: trcb.Read, Meta: d.Meta, Points: reqPoints})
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
func (d *deviceModel) Write(wf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	nopassPoint := make([]trcb.Point, 0)
	req := &trcb.LogicFrame{}
	if wf.Meta == nil {
		wf.Meta = trcb.Meta{}
	}
	for k, v := range d.Meta {
		// 允许业务侧覆盖这个  Meta
		if _, ok := wf.Meta[k]; !ok {
			wf.Meta[k] = v
		}
	}
	reqPoint := make([]trcb.Point, 0)
	// 拦截 LogicFrame 为Id 写入物模型的id 如果id不存在 则不拦截
	for i := 0; i < len(wf.Points); i++ {
		if wf.Points[i].ID != "" {
			cmd := wf.Cmd
			if md, ok := d.pointMap[wf.Points[i].ID]; ok {
				if cmd == trcb.Read {
					// 读命令拦截只写的
					if md.Act == trcb.CanWrite {
						wf.Points[i].StrValue = "no permissions"
						nopassPoint = append(nopassPoint, wf.Points[i])
						continue
					}
				}
				if cmd == trcb.Write {
					if md.Per != "" {
						fun := vm.NewFun(md.Per, "", d.Meta)
						r, err := fun.DoWithValues(wf.Points[i].Value)
						if err != nil {
							wf.Points[i].StrValue = err.Error()
						}
						result, err := json.Marshal(r)
						if err != nil {
							wf.Points[i].StrValue = err.Error()
						} else {
							if r["status"] == float64(0) {
								wf.Points[i].StrValue = r["msg"].(string)
							} else {
								wf.Points[i].StrValue = string(result)
							}
						}
						nopassPoint = append(nopassPoint, wf.Points[i])
						break
					}

					// 写命令拦截只读的
					if md.Act == trcb.CanRead {
						wf.Points[i].StrValue = "no permissions"
						nopassPoint = append(nopassPoint, wf.Points[i])
						continue
					}
					//限制步长
					if md.Step != 0 {
						// 对步长取绝对值
						step := math.Abs(md.Step)
						// 对缓存值 进行比较
						if shadows, ok := d.shadows.Load(wf.Points[i].ID); ok {
							shadow := shadows.(*trcb.PointWapper)
							diff := shadow.Value - wf.Points[i].Value
							if diff > step || diff < -step {
								wf.Points[i].StrValue = "step is over size"
								nopassPoint = append(nopassPoint, wf.Points[i])
								continue
							}
							// 放行

						} else {
							// ! 对于限制步长的设备点位 如果无法获取影子 则认为无法设置
							wf.Points[i].StrValue = "no shadows can be set"
							nopassPoint = append(nopassPoint, wf.Points[i])
							continue
						}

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
		// ! 采集地址不为空才加入到请求中 此处设计是为了允许 调用方绕过 设备点位配置的安全检查直接点位值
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
	d.Run = true
	for d.Run {
		func(d *deviceModel) {
			l := lua.NewState()
			defer l.Close()
			// 采集等待时间
			time.Sleep(time.Duration(d.Interval) * time.Millisecond)
			resp, err := d.ReadAll()

			prev, _ := d.Get(d.Model.ID)

			if err != nil {
				// 读取失败：保留最后已知值，只把模型状态标成离线。
				// 绝不写入空快照，否则看板上的点位会凭空消失。
				if snap := offlineModel(d.Model.ID, d.Name, d.Meta, prev); snap != nil {
					d.Set(snap)
				}
				return
			}

			if resp == nil || len(resp.Points) == 0 {
				// 本轮没有点位到期（都处于慢队列退避）：保持上次快照。
				// 这里也跳过了计算点求值——没有输入就没有可算的东西。
				return
			}

			// 基值：本轮读数与上次快照合并。
			//
			// 驱动并不用 error 表示失败：mb 的 doRead 在读取失败时会把点位
			// 原样塞回结果集，只是把 Code 置非 0、Value 留成 0。直接使用会把
			// 看板上的数值清零，所以失败点位沿用上次的已知值。
			prevPoints := []trcb.Point(nil)
			if prev != nil {
				prevPoints = prev.Points
			}
			base := mergePoints(prevPoints, resp.Points)

			// 计算点基于基值求值：上游点位失败时用的是它的最后已知值，
			// 而不是被清零的 0。
			l.PreloadModule("context", vm.Loader)
			computed := computePoints(l, d.Points, base)

			// 计算点回填；求值失败的点同样保留上次的值
			points := mergePoints(base, computed)

			// 慢队列 / 影子：只看本轮真实读数，不含计算点
			for _, resPoint := range resp.Points {
				if resPoint.Code != 0 {
					if sp, ok := d.slowPoint[resPoint.ID]; ok {
						sp.LastFailTime = time.Now().UnixMilli()
						if sp.NoFaster {
							sp.Slower()
						} else {
							if sp.IsFaster {
								sp.NoFaster = true
								sp.NextUpdateTime = time.Now().UnixMilli() + int64(sp.LastDely)
							} else {
								sp.Slower()
							}
						}
					} else {
						d.slowPoint[resPoint.ID] = trcb.NewPointWapperWithFail(resPoint)
					}

				} else {
					d.shadows.Store(resPoint.ID, trcb.NewPointWapper(resPoint))
					// 并不是立刻从慢队列中移除 而是尝试减少延时
					if sp, ok := d.slowPoint[resPoint.ID]; ok {
						if !sp.NoFaster {
							// 如果连续 10分钟没有出现异常 则尝试减少延迟
							if time.Now().UnixMilli()-sp.LastFailTime > 10*60*1000 {
								sp.LastDely = sp.Dely
								sp.Faster()
								sp.IsFaster = true
							}
						}
						sp.NextUpdateTime = time.Now().UnixMilli() + int64(sp.Dely)
						if sp.Dely <= 0 {
							// 延迟时间归零 从慢队列中移除
							delete(d.slowPoint, resPoint.ID)
						}

					}

				}
			}

			d.Set(&trcb.Model{
				ID:     d.Model.ID,
				Name:   d.Name,
				Meta:   d.Meta,
				Points: points,
				Status: statusOf(resp.Points),
			})
		}(d)
	}
	return nil
}

func NewDeviceModel(dev trcb.Device, model trcb.Model, store trcb.StatusStorage, params model.ParamModel) trcb.DeviceModel {
	pm := make(map[string]trcb.Point)
	for _, p := range model.Points {
		pm[p.ID] = p
	}
	return &deviceModel{Device: dev, Model: model, StatusStorage: store, pointMap: pm, Params: params, slowPoint: make(map[string]*trcb.PointWapper)}
}

// computePoints 求值本轮的计算点（Point.Ca），返回新增的点位。
//
// dm 是本轮采集值的 Lua 表，键为点位 ID，例如 dm['1#SOC']。
// 计算点按顺序求值并即时写回 dm，因此计算点之间可以互相引用。
//
// 注意：这里必须把采集结果注入 dm。历史上这段代码只执行了 Ca 表达式，
// 却从未定义 dm，导致所有引用 dm[...] 的计算点都会 Lua 运行时报错、
// 取值恒为 0（错误信息落在 StrValue 里）。
func computePoints(l *lua.LState, defs []trcb.Point, readings []trcb.Point) []trcb.Point {
	dm := l.NewTable()
	for _, r := range readings {
		dm.RawSetString(r.ID, lua.LNumber(r.Value))
	}
	l.SetGlobal("dm", dm)

	var out []trcb.Point
	for _, p := range defs {
		if p.Ca == "" {
			continue
		}

		if err := l.DoString(global.LUA_PATH + Request + p.Ca); err != nil {
			p.StrValue = err.Error()
			p.Code = 1 // 标记失败，合并时保留上一次的值
			out = append(out, p)
			continue
		}

		v, err := strconv.ParseFloat(l.Get(-1).String(), 64)
		if err != nil {
			p.StrValue = err.Error()
			p.Code = 1
			out = append(out, p)
			continue
		}

		p.Value = v
		out = append(out, p)

		// 即时写回，允许后面的计算点引用它
		dm.RawSetString(p.ID, lua.LNumber(v))
	}
	return out
}

// 采集任务状态。
const (
	statusOnline  int32 = 1 // 本轮采到了数据
	statusOffline int32 = 0 // 本轮全部失败
)

// offlineModel 读取失败（驱动真的返回 error）时的快照：
// 保留上一次的整份取值，只把状态标成离线。
//
// prev 为 nil（从未采到过数据）时返回 nil，让看板维持
// "还没有采集到数据"，而不是显示一堆 0。
func offlineModel(id, name string, meta trcb.Meta, prev *trcb.Model) *trcb.Model {
	if prev == nil {
		return nil
	}
	return &trcb.Model{ID: id, Name: name, Meta: meta, Points: prev.Points, Status: statusOffline}
}

// statusOf 根据本轮真实读数判断模型状态。
func statusOf(readings []trcb.Point) int32 {
	if len(readings) == 0 {
		return statusOffline
	}
	for _, r := range readings {
		if r.Code == 0 {
			return statusOnline
		}
	}
	return statusOffline
}

// mergePoints 以上次快照为底，用本轮读数逐点覆盖。
//
//   - 成功读到的点位（Code == 0）：整体替换
//   - 失败的点位（Code != 0）：保留上次的数值，只更新错误码与错误信息
//   - 本轮未涉及的点位（处于慢队列退避）：原样保留
//
// 效果是看板始终显示"最后已知值 + 当前状态"：设备一掉线，
// 数值不会变成 0，点位也不会从列表里消失。
func mergePoints(prev, readings []trcb.Point) []trcb.Point {
	out := make([]trcb.Point, len(prev))
	copy(out, prev)

	idx := make(map[string]int, len(out))
	for i, p := range out {
		idx[p.ID] = i
	}

	for _, r := range readings {
		i, ok := idx[r.ID]
		if !ok {
			out = append(out, r)
			idx[r.ID] = len(out) - 1
			continue
		}
		if r.Code != 0 {
			r.Value = out[i].Value // 失败时保留上次的数值
		}
		out[i] = r
	}
	return out
}

package trcb

import (
	"sync"
	"time"
)

// 默认重试次数
const dely = 2 * 1000

// 最大重试时间
const maxDelay = 4000 * 1000

type PointWapper struct {
	LastFailTime   int64
	LastDely       int64
	IsFaster       bool
	mid            string
	NextUpdateTime int64
	Dely           int64
	NoFaster       bool
	Point
}

func NewPointWapperWithFail(point Point) *PointWapper {
	return &PointWapper{Point: point, NextUpdateTime: time.Now().UnixMilli() + dely, Dely: dely}
}
func NewPointWapper(point Point) *PointWapper {
	return &PointWapper{Point: point}
}

// 指数退避 重新采集时间
func (p *PointWapper) Slower() {
	p.Dely = p.Dely * 2
	if p.Dely > maxDelay {
		p.Dely = maxDelay
	}
	p.NextUpdateTime = time.Now().UnixMilli() + int64(p.Dely)
}
func (p *PointWapper) Faster() {
	p.Dely = p.Dely / 2
	p.NextUpdateTime = time.Now().UnixMilli() + int64(p.Dely)
}

type Barriers interface {
	Filter([]*Model) []*Model
	Reset()
}

// 数据上送的屏障 采集数据会在这里存一个 影子 如果出现数据变化就会拦截
type barriersImpl struct {
	ValueShadow sync.Map
	sync.Mutex
}

func NewBarriers() Barriers {
	return &barriersImpl{}
}

// 过滤
func (b *barriersImpl) Filter(newValue []*Model) []*Model {
	b.Lock()
	defer b.Unlock()
	resp := make([]*Model, 0)
	for _, modle := range newValue {
		respModle := b.filter(modle)
		if respModle == nil {
			continue
		}
		if len(respModle.Points) > 0 {
			resp = append(resp, respModle)
		}
	}
	return resp
}
func (b *barriersImpl) filter(modle *Model) *Model {
	respModle := &Model{ID: modle.ID, Name: modle.Name, Points: make([]Point, 0)}
	for _, point := range modle.Points {
		if v, ok := b.ValueShadow.Load(b.token(modle.ID, point.ID)); ok {
			// 获取到影子
			shadow := v.(PointWapper)
			// 获取到影子中的point
			shadowPoint := shadow.Point
			// 如果值变化了
			if point.Type == Hex || point.Type == Str {
				if point.StrValue != shadow.StrValue {
					respModle.Points = append(respModle.Points, point)
				}
			} else {
				if point.Value != shadowPoint.Value {
					respModle.Points = append(respModle.Points, point)
				}
			}
			// 更新影子
			b.ValueShadow.Store(b.token(modle.ID, point.ID), PointWapper{mid: modle.ID, Point: point})

		} else {
			// 没获取到影子 直接返回
			respModle.Points = append(respModle.Points, point)
			b.ValueShadow.Store(b.token(modle.ID, point.ID), PointWapper{mid: modle.ID, Point: point})
		}
	}
	return respModle
}

// 重置缓存屏障
func (b *barriersImpl) Reset() {
	b.Lock()
	defer b.Unlock()
	// 清空 缓存值
	b.ValueShadow = sync.Map{}
}

// 生成点值 签名 以 模型id-点位id  避免无意义的多次循环
func (b *barriersImpl) token(mid string, pid string) string {
	return mid + "-" + pid
}

package core

import (
	"sync"
	"trcb"
)

type PointWapper struct {
	mid string
	trcb.Point
}

type Barriers interface {
	Filter([]*trcb.Model) []*trcb.Model
}

// 数据上送的屏障 采集数据会在这里存一个 影子 如果出现数据变化就会拦截
type barriersImpl struct {
	ValueShadow sync.Map
}

func NewBarriers() Barriers {
	return &barriersImpl{}
}

// 多线程调用的话 会出现脏值 该方法并没有对线程进行加锁
func (b *barriersImpl) Filter(newValue []*trcb.Model) []*trcb.Model {
	resp := make([]*trcb.Model, 0)
	for _, modle := range newValue {
		respModle := &trcb.Model{ID: modle.ID, Name: modle.Name, Points: make([]trcb.Point, 0)}
		// 与ValueShadow 里面的 PointWapper 对比值如果值变化 则通过屏障
		for _, point := range modle.Points {
			if v, ok := b.ValueShadow.Load(b.token(modle.ID, point.ID)); ok {
				// 获取到影子
				shadow := v.(PointWapper)
				// 获取到影子中的point
				shadowPoint := shadow.Point
				// 如果值变化了
				if point.Type == trcb.Hex || point.Type == trcb.Str {
					if point.StrValue != shadow.StrValue {
						respModle.Points = append(respModle.Points, point)
					}
				} else {
					if point.Value != shadowPoint.Value {
						respModle.Points = append(respModle.Points, point)
					}
				}
				// 更新影子
				b.ValueShadow.Store(b.token(modle.ID, point.ID), PointWapper{modle.ID, point})

			} else {
				// 没获取到影子 直接返回
				respModle.Points = append(respModle.Points, point)
				b.ValueShadow.Store(b.token(modle.ID, point.ID), PointWapper{modle.ID, point})
			}
		}
		if len(respModle.Points) > 0 {
			resp = append(resp, respModle)
		}
	}
	return resp

}

// 生成点值 签名 以 模型id-点位id  避免无意义的多次循环
func (b *barriersImpl) token(mid string, pid string) string {
	return mid + "-" + pid
}

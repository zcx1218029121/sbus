package trcb

import "errors"

var ErrStatsNil = errors.New("err:stats nil")

// 存储采集数据的值
type StatsStorage interface {
	Set(id string, ps []Point)
	All() map[string][]Point
	Get(id string) []Point
}

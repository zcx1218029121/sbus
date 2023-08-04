package trcb

import "errors"

var ErrStatsNil = errors.New("err:stats nil")

type StatsStorage interface{}

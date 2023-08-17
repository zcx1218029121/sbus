package trcb

import (
	"errors"
	"sync"
)

var ErrStatsNil = errors.New("err:stats nil")
var _ StatusStorage = (*StatusStorageImpl)(nil)

type StatusStorage interface {
	Set(model *Model)
	All() []*Model
	Get(id string) (*Model, bool)
}
type StatusStorageImpl struct {
	sync.Map
}

// All implements StatsStorage.
func (d *StatusStorageImpl) All() []*Model {
	result := make([]*Model, 0)
	d.Range(func(key, value interface{}) bool {
		result = append(result, value.(*Model))
		return true
	})
	return result
}

// Get implements StatsStorage.
func (s *StatusStorageImpl) Get(id string) (*Model, bool) {
	if id == "" {
		return nil, false
	}
	if v, ok := s.Load(id); ok {
		return v.(*Model), true
	} else {
		return nil, false
	}
}

// Set implements StatsStorage.
func (s *StatusStorageImpl) Set(model *Model) {
	s.Store(model.ID, model)
}
func NewStatsStorage() StatusStorage {
	return &StatusStorageImpl{}
}

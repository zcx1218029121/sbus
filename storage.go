package trcb

import (
	"errors"
	"sync"
)

var ErrStatsNil = errors.New("err:stats nil")
var _ StatsStorage = (*statsStorageImpl)(nil)
type StatsStorage interface {
	Set(model *Model)
	All() []*Model
	Get(id string) (*Model, bool)
}
type statsStorageImpl struct {
	sync.Map
}

// All implements StatsStorage.
func (d *statsStorageImpl) All() []*Model {
	result := make([]*Model, 0)
	d.Range(func(key, value interface{}) bool {
		result = append(result, value.(*Model))
		return true
	})
	return result
}

// Get implements StatsStorage.
func (s *statsStorageImpl) Get(id string) (*Model, bool) {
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
func (s *statsStorageImpl) Set(model *Model) {
	s.Store(model.ID, model)
}
func NewStatsStorage() StatsStorage {
	return &statsStorageImpl{}
}

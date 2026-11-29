package config

import (
	"errors"

	"gorm.io/gorm"
)

// ErrBusConfigNotFound 还没有保存过总线配置。
var ErrBusConfigNotFound = errors.New("总线配置不存在")

// BusConfig 读取总线配置。
func (s *Store) BusConfig() (BusConfig, error) {
	var c BusConfig
	if err := s.db.First(&c, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c, ErrBusConfigNotFound
		}
		return c, err
	}
	return c, nil
}

// SaveBusConfig 保存总线配置（单行，ID 固定 1）。
func (s *Store) SaveBusConfig(c BusConfig) error {
	c.ID = 1
	return s.db.Save(&c).Error
}

package config

import (
	"errors"

	"gorm.io/gorm"
)

// ErrNorthConfigNotFound 还没有保存过北向配置。
var ErrNorthConfigNotFound = errors.New("北向配置不存在")

// NorthConfig 读取北向配置。
func (s *Store) NorthConfig() (NorthConfig, error) {
	var c NorthConfig
	if err := s.db.First(&c, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c, ErrNorthConfigNotFound
		}
		return c, err
	}
	return c, nil
}

// SaveNorthConfig 保存北向配置（单行，ID 固定 1）。
func (s *Store) SaveNorthConfig(c NorthConfig) error {
	c.ID = 1
	return s.db.Save(&c).Error
}

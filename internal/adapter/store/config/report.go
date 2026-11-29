package config

import (
	"errors"

	"gorm.io/gorm"
)

// ErrReportConfigNotFound 还没有保存过上报配置。
var ErrReportConfigNotFound = errors.New("上报配置不存在")

// ReportConfig 读取上报配置。
func (s *Store) ReportConfig() (ReportConfig, error) {
	var c ReportConfig
	if err := s.db.First(&c, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c, ErrReportConfigNotFound
		}
		return c, err
	}
	return c, nil
}

// SaveReportConfig 保存上报配置（单行，ID 固定 1）。
func (s *Store) SaveReportConfig(c ReportConfig) error {
	c.ID = 1
	return s.db.Save(&c).Error
}

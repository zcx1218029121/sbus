package jobs

import (
	"errors"
	"time"

	"trcb/model"

	"gorm.io/gorm"
)

// Store 任务定义的持久化。
type Store struct{ db *gorm.DB }

// NewStore 创建存储并建表。
func NewStore(db *gorm.DB) (*Store, error) {
	if err := db.AutoMigrate(&model.Job{}); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

// ErrNotFound 任务不存在。
var ErrNotFound = errors.New("任务不存在")

// List 全部任务定义。
func (s *Store) List() ([]model.Job, error) {
	var out []model.Job
	err := s.db.Order("id asc").Find(&out).Error
	return out, err
}

// Get 单个任务。
func (s *Store) Get(id uint) (model.Job, error) {
	var j model.Job
	if err := s.db.First(&j, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return j, ErrNotFound
		}
		return j, err
	}
	return j, nil
}

// Save 新增或更新，并重算下次触发时间。
func (s *Store) Save(j *model.Job, now time.Time) error {
	if j.Name == "" {
		return errors.New("任务名不能为空")
	}
	if err := Validate(j.Trigger, j.IntervalSec, j.Cron); err != nil {
		return err
	}

	// 重算下次触发：手动模式不排期
	j.NextRunAt = 0
	if j.Enabled {
		if next, ok := NextRun(j.Trigger, j.IntervalSec, j.Cron, now); ok {
			j.NextRunAt = next.Unix()
		}
	}

	return s.db.Save(j).Error
}

// Delete 删除任务定义（已有的执行记录保留）。
func (s *Store) Delete(id uint) error {
	return s.db.Delete(&model.Job{}, id).Error
}

// ByName 按任务名取定义。脚本里用名字触发任务。
func (s *Store) ByName(name string) (model.Job, error) {
	var j model.Job
	if err := s.db.Where("name = ?", name).First(&j).Error; err != nil {
		return j, err
	}
	return j, nil
}

// Due 取出到点该执行的任务。
func (s *Store) Due(now time.Time) ([]model.Job, error) {
	var out []model.Job
	err := s.db.Where("enabled = ? AND next_run_at > 0 AND next_run_at <= ?", true, now.Unix()).
		Order("id asc").Find(&out).Error
	return out, err
}

// MarkRun 记录一次触发。
func (s *Store) MarkRun(id uint, lastRunAt, nextRunAt int64) error {
	return s.db.Model(&model.Job{}).Where("id = ?", id).Updates(map[string]any{
		"last_run_at": lastRunAt,
		"next_run_at": nextRunAt,
	}).Error
}

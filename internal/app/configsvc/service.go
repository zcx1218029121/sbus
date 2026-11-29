// Package configsvc 是物模型配置的应用服务：校验 -> 落库 -> 热应用。
//
// 它是配置写入的唯一入口。三条硬性约束：
//
//  1. 校验先行：任何写入都必须先过 configcheck，坏配置连库都进不去。
//     启动门禁因此只是最后一道保险，而不是唯一防线。
//  2. 先落库后应用：库是权威源，应用失败不会让库和运行时不一致
//     （重启即可恢复）。
//  3. 只重建受影响的模型：不整体重启采集，其他模型的采集不中断。
package configsvc

import (
	"errors"
	"sort"
	"strings"

	"trcb"
	"trcb/conf"
	cfgsvc "trcb/internal/adapter/store/config"
	"trcb/internal/app/configcheck"

	"gorm.io/gorm"
)

// ErrNotFound 模型不存在。
var ErrNotFound = errors.New("configsvc: 模型不存在")

// Applier 把配置变更应用到运行时（重建/停止采集任务）。
// 由装配层注入，测试可替换为假实现。
type Applier interface {
	// Apply 重建指定模型的采集任务。返回是否成功构建。
	Apply(m trcb.Model) bool
	// Remove 停止并移除指定模型的采集任务。
	Remove(id string) bool
}

// Service 配置应用服务。
type Service struct {
	Store   *cfgsvc.Store
	Applier Applier
}

// New 创建服务。
func New(store *cfgsvc.Store, applier Applier) *Service {
	return &Service{Store: store, Applier: applier}
}

// List 列出全部物模型及其点位。
func (s *Service) List() ([]trcb.Model, error) {
	models, err := s.Store.Models()
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(models))
	for id := range models {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make([]trcb.Model, 0, len(ids))
	for _, id := range ids {
		out = append(out, models[id])
	}
	return out, nil
}

// Get 读取单个物模型。
func (s *Service) Get(id string) (trcb.Model, error) {
	m, err := s.Store.GetModel(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return trcb.Model{}, ErrNotFound
	}
	return m, err
}

// Save 校验并保存一个物模型（含点位），随后热应用。
//
// 返回的 Report.Errors > 0 表示被校验拦下，此时**没有落库**。
func (s *Service) Save(m trcb.Model) (configcheck.Report, error) {
	if strings.TrimSpace(m.ID) == "" {
		return rejectModelIDEmpty(), nil
	}

	rep, err := s.validate(m)
	if err != nil {
		return rep, err
	}
	if rep.Errors > 0 {
		return rep, nil
	}

	if err := s.Store.SaveModel(m); err != nil {
		return rep, err
	}
	if s.Applier != nil {
		s.Applier.Apply(m)
	}
	return rep, nil
}

// Delete 删除物模型并停止其采集任务。
func (s *Service) Delete(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("configsvc: 模型 ID 不能为空")
	}
	if err := s.Store.DeleteModel(id); err != nil {
		return err
	}
	if s.Applier != nil {
		s.Applier.Remove(id)
	}
	return nil
}

// Validate 只校验不落库，供前端"保存前预检"使用。
//
// 新建模型时还没有 ID，因此这里不要求 ID 非空（Save 才要求）。
// 用一个占位 ID 让报错信息可读。
func (s *Service) Validate(m trcb.Model) (configcheck.Report, error) {
	if strings.TrimSpace(m.ID) == "" {
		m.ID = "(new)"
	}
	return s.validate(m)
}

// validate 以库里的通道为上下文校验单个模型。
func (s *Service) validate(m trcb.Model) (configcheck.Report, error) {
	channels, err := s.Store.Channels()
	if err != nil {
		return configcheck.Report{}, err
	}
	cfg := &conf.Config{
		Devices: channels,
		Model:   map[string]trcb.Model{m.ID: m},
	}
	return configcheck.Validate(cfg, configcheck.Options{}), nil
}

func rejectModelIDEmpty() configcheck.Report {
	return configcheck.Report{
		Errors: 1,
		Issues: []configcheck.Issue{{
			Level: configcheck.LevelError,
			Code:  "MODEL001",
			Msg:   "模型 ID 不能为空",
		}},
	}
}

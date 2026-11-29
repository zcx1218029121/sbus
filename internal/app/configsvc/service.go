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
	"fmt"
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
	// ApplyChannel 重建通道设备及其上所有模型的采集任务。
	ApplyChannel(id string, ch conf.Device, models []trcb.Model) bool
}

// Service 配置应用服务。
type Service struct {
	Store   *cfgsvc.Store
	Applier Applier

	// HasProtocol 判断协议是否已注册。
	//
	// 为空时回退到 trcb.GetBuilder（生产环境由 cmd/main.go 的空白 import
	// 触发驱动 init）注册。测试注入假实现，避免为了跑单元测试而把
	// modbus/645 整套驱动拖进来。
	HasProtocol func(protocol string) bool
}

// hasProtocol 判断协议是否可用。
func (s *Service) hasProtocol(protocol string) bool {
	if s.HasProtocol != nil {
		return s.HasProtocol(protocol)
	}
	_, ok := trcb.GetBuilder(protocol)
	return ok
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
	return reject("MODEL001", "模型 ID 不能为空")
}

// ---- 通道 ----

// GetChannel 读取单个通道。
func (s *Service) GetChannel(id string) (conf.Device, error) {
	ch, err := s.Store.GetChannel(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return conf.Device{}, ErrNotFound
	}
	return ch, err
}

// SaveChannel 校验并保存通道，随后热重建该通道上的采集任务。
//
// 通道只能校验"必然不可用"的情况（协议未注册、既无串口名也无 tcp 地址）。
// 串口参数、超时、延迟等取值不作校验——不同设备有各自的非标用法。
func (s *Service) SaveChannel(id string, ch conf.Device) (configcheck.Report, error) {
	if strings.TrimSpace(id) == "" {
		return reject("CHN000", "通道 ID 不能为空"), nil
	}
	if !s.hasProtocol(ch.P) {
		return reject("CHN001", fmt.Sprintf("不支持的协议 %q（可用协议见 /api/sys/protocols）", ch.P)), nil
	}
	if strings.TrimSpace(ch.Rtu.Name) == "" && strings.TrimSpace(ch.Address) == "" {
		return reject("CHN002", "通道既没有串口名也没有 tcp 地址，无法建立连接"), nil
	}

	if err := s.Store.SaveChannel(id, ch); err != nil {
		return configcheck.Report{}, err
	}
	if s.Applier != nil {
		s.Applier.ApplyChannel(id, ch, s.modelsOfChannel(id))
	}
	return configcheck.Report{}, nil
}

// DeleteChannel 删除通道。
//
// 仍被模型引用时拒绝删除：删掉会让那些模型在下次启动时被静默丢弃，
// 不如在这里直接报错，让操作者先解绑。
func (s *Service) DeleteChannel(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("configsvc: 通道 ID 不能为空")
	}

	models := s.modelsOfChannel(id)
	if len(models) > 0 {
		names := make([]string, 0, len(models))
		for _, m := range models {
			names = append(names, m.ID)
		}
		sort.Strings(names)
		return fmt.Errorf("通道 %s 仍被 %d 个模型引用（%s），请先删除或改绑这些模型",
			id, len(models), strings.Join(names, ", "))
	}

	return s.Store.DeleteChannel(id)
}

// modelsOfChannel 返回引用该通道的模型。
func (s *Service) modelsOfChannel(channelID string) []trcb.Model {
	all, err := s.Store.Models()
	if err != nil {
		return nil
	}
	out := make([]trcb.Model, 0, len(all))
	for _, m := range all {
		if m.Device == channelID {
			out = append(out, m)
		}
	}
	return out
}

// reject 构造一条校验失败报告。
func reject(code, msg string) configcheck.Report {
	return configcheck.Report{
		Errors: 1,
		Issues: []configcheck.Issue{{Level: configcheck.LevelError, Code: code, Msg: msg}},
	}
}

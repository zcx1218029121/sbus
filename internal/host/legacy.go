// Package host 实现 vm.Host，把原有的包级全局变量收拢到一个适配层里。
//
// 这是迁移期的过渡实现：它仍然读 global，但**只有这一个文件**读。
// internal/vm 从"直接摸 global 36 处"变成"依赖一个接口"，
// 下一步把这里的 global 换成显式注入的依赖即可，vm 不用再改。
//
// 顺带修掉三个真实缺陷（改造前调用即 nil panic）：
//   - publish        -> GVA_CLI 从未赋值
//   - getModeldev    -> GVA_API 从未赋值
//   - setBachBySeq   -> GVA_DB  从未赋值（且该用 GVA_Branchdb）
package host

import (
	"errors"

	"trcb"
	"trcb/global"
	"trcb/internal/vm"
	"trcb/model"

	"gorm.io/gorm"
)

var _ vm.Host = Legacy{}

// Legacy 是直接读 global 的宿主实现。
type Legacy struct{}

// Install 安装宿主实现，必须在任何脚本执行前调用。
func Install() { vm.SetHost(Legacy{}) }

// ---- 脚本基础设施 ----

func (Legacy) LuaPath() string { return global.LUA_PATH }

func (Legacy) DeviceID() string {
	if global.GVA_CONFIG == nil {
		return ""
	}
	return global.GVA_CONFIG.Local.Number
}

// ---- 南向 ----

func (Legacy) Model(modelID string) (*trcb.Model, bool) {
	if global.GVA_STORE == nil {
		return nil, false
	}
	return global.GVA_STORE.Get(modelID)
}

func (Legacy) AllModels() []*trcb.Model {
	if global.GVA_STORE == nil {
		return nil
	}
	return global.GVA_STORE.All()
}

func (Legacy) Device(modelID string) (trcb.DeviceModel, bool) {
	if global.GVA_DMS == nil {
		return nil, false
	}
	return global.GVA_DMS.Get(modelID)
}

// ---- 北向 ----

func (Legacy) Publish(topic string, qos byte, retained bool, payload any) error {
	if global.GVA_CLI == nil {
		// 改造前这里直接 nil panic。现在返回错误，让脚本能捕获。
		return errors.New("host: MQTT 客户端未初始化")
	}
	return global.GVA_CLI.Publish(topic, qos, retained, payload).Error()
}

func (Legacy) UpstreamModel(modelID string) (*trcb.Model, bool) {
	if global.GVA_API == nil {
		// 改造前这里直接 nil panic。
		return nil, false
	}
	return global.GVA_API.GetModel(modelID)
}

// ---- 参数 ----

func (Legacy) Param(key string) (*model.Param, error) {
	if global.GVA_PARAMS == nil {
		return nil, vm.ErrNotFound
	}
	p, err := global.GVA_PARAMS.GetParam(key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, vm.ErrNotFound
		}
		return nil, err
	}
	return p, nil
}

func (Legacy) InsertParam(p *model.Param) error {
	if global.GVA_PARAMS == nil {
		return errors.New("host: 参数库未初始化")
	}
	return global.GVA_PARAMS.Insert(p)
}

func (Legacy) SaveParam(p *model.Param) error {
	if global.GVA_PARAMS == nil {
		return errors.New("host: 参数库未初始化")
	}
	return global.GVA_PARAMS.UpdateParamById(p)
}

func (Legacy) DeleteParam(key string) error {
	if global.GVA_PARAMS == nil {
		return errors.New("host: 参数库未初始化")
	}
	return global.GVA_PARAMS.DeleteParam(key)
}

// ---- 编排运行时 ----

// activeRuns 由编排运行时注入。启动阶段绑定一次，之后只读。
var activeRuns func() []*model.MainBranch

// BindActiveRuns 绑定在途任务来源，取代对 global.GVA_BACH 的依赖。
func BindActiveRuns(f func() []*model.MainBranch) { activeRuns = f }

// ReportApp 向指定通道上报一次。
func (Legacy) ReportApp(name string) error {
	if global.UplinkReportApp == nil {
		return errors.New("host: 上报未初始化")
	}
	return global.UplinkReportApp(name)
}

// Report 立即执行一次上报。
//
// 定时上报现在是任务（见 app/jobs），任务步骤调用它；
// 变化上报同样是一个函数，谁需要谁调。
func (Legacy) Report(mode string, models []string) error {
	if global.UplinkReport == nil {
		return errors.New("host: 上报未初始化")
	}
	return global.UplinkReport(mode, models)
}

// RunJob 按任务名触发一次执行。
//
// 脚本通过 ctx.runJob("名字", { ... }) 调用：协议帧进来 → 接缝转成标准任务
// → 触发一段预先编排好的控制流程。控制逻辑不写在协议脚本里，改流程不用
// 动协议适配。
func (Legacy) RunJob(name string, params map[string]any) (string, error) {
	if global.GVA_JOBSCHED == nil {
		return "", errors.New("host: 任务调度未初始化")
	}
	return global.GVA_JOBSCHED.TriggerByName(name, params)
}

func (Legacy) ActiveBranches() []*model.MainBranch {
	if activeRuns != nil {
		return activeRuns()
	}
	return global.GVA_BACH
}

// SetBranchMod 修正了原实现的取库错误：MainBranch 在 branch.db 里，
// 原代码用的是从未赋值的 global.GVA_DB。
func (Legacy) SetBranchMod(seq string, mod int) error {
	if global.GVA_Branchdb == nil {
		return errors.New("host: 分支库未初始化")
	}
	return global.GVA_Branchdb.Model(&model.MainBranch{}).
		Where("seq=?", seq).Update("mod", mod).Error
}

func (Legacy) ResetBarrier() {
	if global.Barriers != nil {
		global.Barriers.Reset()
	}
}

// ---- 平台（用户表）----

func (Legacy) RootUser() (*model.User, error) {
	var u model.User
	if global.GVA_USER_DB == nil {
		return nil, errors.New("host: 用户库未初始化")
	}
	if err := global.GVA_USER_DB.Where("username = ?", "root").First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (Legacy) UserByName(name string) (*model.User, error) {
	var u model.User
	if global.GVA_USER_DB == nil {
		return nil, errors.New("host: 用户库未初始化")
	}
	if err := global.GVA_USER_DB.Where("username = ?", name).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (Legacy) SaveUser(u *model.User) error {
	if global.GVA_USER_DB == nil {
		return errors.New("host: 用户库未初始化")
	}
	return global.GVA_USER_DB.Save(u).Error
}

func (Legacy) UpdateUserStruct(u *model.User) error {
	if global.GVA_USER_DB == nil {
		return errors.New("host: 用户库未初始化")
	}
	return global.GVA_USER_DB.Updates(u).Error
}

func (Legacy) UpdateUserFields(u *model.User, fields map[string]any) error {
	if global.GVA_USER_DB == nil {
		return errors.New("host: 用户库未初始化")
	}
	return global.GVA_USER_DB.Model(u).Updates(fields).Error
}

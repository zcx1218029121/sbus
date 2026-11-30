package vm

import (
	"errors"

	"trcb"
	"trcb/model"
)

// ErrNotFound 表示记录不存在。
//
// 它的存在是为了把 gorm.ErrRecordNotFound 从 vm 包里赶出去：
// 脚本引擎不应该为了判断一条记录存不存在就依赖 ORM。
var ErrNotFound = errors.New("vm: record not found")

// Host 是 Lua 脚本能触达外部世界的**唯一**通道。
//
// 改造前，internal/vm 直接引用 global.* 共 36 处，脚本能力面横跨
// 设备状态、设备驱动、MQTT、REST、SQLite、上报屏障。后果是：
//   - 脚本引擎无法单测（必须有真设备、真库、真 broker）
//   - 依赖方向无法被编译器约束
//   - GVA_CLI / GVA_API / GVA_DB 三个全局从未被赋值，对应 Lua 函数一调用就 panic
//
// 现在全部收敛到这一个接口。Host 的实现放在 internal/host（适配层），
// vm 只依赖接口，不认识 global。
//
// 说明：这是迁移期的中间接缝。等 internal/app/workflow 接管编排后，
// 这里会进一步收敛为 port.ScriptHost（domain 类型、带 context）。
// 当前刻意保留 trcb.Model / model.Param 等旧类型，以保证 Lua 侧行为
// 与改造前**逐字节一致**，现场脚本零改动。
type Host interface {
	// ---- 脚本基础设施 ----
	// LuaPath 返回注入到每段脚本前面的 Lua 语句（设置 package.path），
	// 不是目录本身。语义等同改造前的 global.LUA_PATH。
	LuaPath() string
	DeviceID() string

	// ---- 南向 ----
	// Model 读取模型当前取值（原 global.GVA_STORE.Get）。
	Model(modelID string) (*trcb.Model, bool)
	// AllModels 读取全部模型当前取值（原 global.GVA_STORE.All）。
	AllModels() []*trcb.Model
	// Device 取得设备驱动以便下发（原 global.GVA_DMS.Get）。
	Device(modelID string) (trcb.DeviceModel, bool)

	// ---- 北向 ----
	// Publish 直接发 MQTT（原 global.GVA_CLI.Publish）。
	Publish(topic string, qos byte, retained bool, payload any) error
	// UpstreamModel 从上游平台拉取模型（原 global.GVA_API.GetModel）。
	UpstreamModel(modelID string) (*trcb.Model, bool)

	// ---- 参数 ----
	Param(key string) (*model.Param, error)
	InsertParam(p *model.Param) error
	SaveParam(p *model.Param) error
	DeleteParam(key string) error

	// ---- 编排运行时 ----
	// ReportApp 向指定通道上报一次（该通道的定时任务调用）。
	ReportApp(name string) error
	// Report 立即执行一次上报。mode: all 全量 / changed 变化。
	Report(mode string, models []string) error
	// RunJob 按任务名触发一次执行，params 为对象入参（会合并进任务参数）。
	// 返回本次执行的 Seq。
	RunJob(name string, params map[string]any) (string, error)
	ActiveBranches() []*model.MainBranch
	SetBranchMod(seq string, mod int) error
	ResetBarrier()

	// ---- 平台（用户表）----
	RootUser() (*model.User, error)
	UserByName(name string) (*model.User, error)
	SaveUser(u *model.User) error
	UpdateUserStruct(u *model.User) error
	UpdateUserFields(u *model.User, fields map[string]any) error
}

var gHost Host

// SetHost 安装宿主实现。必须在任何脚本执行前调用。
func SetHost(h Host) { gHost = h }

// HostInstalled 供启动自检使用。
func HostInstalled() bool { return gHost != nil }

func host() Host {
	if gHost == nil {
		// 这是装配期的编程错误，不是运行时故障：宁可启动即炸，
		// 也不要让脚本在半残状态下静默失败。
		panic("vm: Host 未安装，请在启动时调用 vm.SetHost(host.Legacy{})")
	}
	return gHost
}

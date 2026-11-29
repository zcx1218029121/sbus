package port

import (
	"context"
	"time"

	"trcb/internal/domain"
)

// ScriptHost 是 Lua 脚本能触达外部世界的唯一通道。
//
// 它取代了现在 internal/vm/fun.go 里 36 处 global.XXX：
// 脚本从"能摸到设备、数据库、MQTT"变成"只能摸这 8 个原子能力"。
//
// Lua 侧 API 保持兼容：ctx.get / ctx.write / ctx.check / ctx.set / ctx.get 不变，
// 只是 Go 侧从包级全局变量变成注入。
type ScriptHost interface {
	// ---- 南向：标量 ----
	ReadItem(ctx context.Context, modelID, itemID string) (domain.Reading, bool)
	WriteItem(ctx context.Context, modelID, itemID string, v float64) (domain.Result, error)

	// WatchItem 阻塞等待某个数据项达到期望值，带超时。
	// 取代现在 check/checkNo 里的 for{} + Sleep 死循环。
	WatchItem(ctx context.Context, modelID, itemID string, expect float64, timeout time.Duration) (domain.Reading, error)

	// ---- 南向：复杂协议 ----
	// Invoke 在会话型协议上执行一个服务。Args 由协议 schema 定义。
	Invoke(ctx context.Context, op domain.Operation) (domain.Result, error)

	// ---- 北向 ----
	Publish(ctx context.Context, env domain.Envelope) error

	// ---- 参数 ----
	GetParam(key string) (string, bool)
	SetParam(key, value string) error
	DeleteParam(key string) error

	// ---- 基础设施 ----
	Log(level, msg string)
}

// StepExecutor 执行一个编排步骤（现在由 trcb.Execution 承担）。
//
// 这是全项目唯一做对了一半的端口抽象，直接沿用：
// LuaExecution 走进程内，RestExecution 走分布式。
type StepExecutor interface {
	Exec(ctx context.Context, des, payload string, params map[string]string) (StepOutcome, error)
}

// StepOutcome 一步的执行结果。
//
// 与现有 lua/resp.lua 的契约一一对应：
//
//	status == 0    -> StatusOK
//	status == -100 -> StatusAbort
//	status == -200 -> StatusGoto + GotoStage
//	其他           -> StatusFail
//
// 保持这个映射，现场脚本零改动。
type StepOutcome struct {
	Status    StepStatus
	GotoStage int
	Result    string
}

type StepStatus uint8

const (
	StepOK StepStatus = iota
	StepAbort
	StepGoto
	StepFail
)

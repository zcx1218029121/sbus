package model

import "gorm.io/gorm"

// 任务触发方式。
const (
	// TriggerManual 只能手动触发
	TriggerManual = "manual"
	// TriggerInterval 每隔 N 秒执行
	TriggerInterval = "interval"
	// TriggerCron 按 cron 表达式执行（5 段：分 时 日 月 周）
	TriggerCron = "cron"
)

// Job 是"任务定义"。
//
// 与 MainBranch 的关系：Job 描述"要做什么、什么时候做"，
// 每次触发产生一条 MainBranch（一次执行）。这样定义可以复用、
// 可以定时，也不必依赖北向下发命令。
type Job struct {
	gorm.Model
	// Name 任务名，唯一；运行的 Seq 以 job-<name>- 开头，便于查历史
	Name string `gorm:"uniqueIndex"`
	// Steps 编译后的平铺步骤（JSON），引擎据此执行
	Steps string
	// Source 原始步骤树（JSON，含条件/循环嵌套）。
	// 编译会展开成跳转脚本，展开后无法还原结构，所以原始树必须单独保留，
	// 前端编辑时读它。
	Source string
	// Trigger manual / interval / cron
	Trigger string
	// IntervalSec TriggerInterval 时的间隔秒数
	IntervalSec int
	// Cron TriggerCron 时的表达式
	Cron string
	// MaxRetry 单步最大重试次数
	MaxRetry uint
	// Params 任务级入参（JSON 字符串）
	Params string
	// Silent 静默执行：不向平台发分支通知。
	//
	// 系统内部任务（比如通道的定时上报）用它——上报动作本身不需要
	// 再产生一条"任务完成"通知广播到所有平台。
	Silent bool `json:"silent"`
	// Enabled 是否启用调度
	Enabled bool
	// LastRunAt 上次触发时间（Unix 秒）
	LastRunAt int64
	// NextRunAt 下次触发时间（Unix 秒）；0 表示不再触发
	NextRunAt int64
}

// JobStep 任务里的一个步骤。
//
// 两种写法：
//   - 低手模式：填 Action + Args，保存时由后端渲染成 Script
//   - 高手模式：Action 为空，直接给 Script
type JobStep struct {
	// Des 目标：空/local 本地；node:S1 指定节点；model:smoke 按能力清单
	Des string `json:"des"`
	// Action 动作 ID（见 jobs.StepTemplates）；为空表示直接写脚本
	Action string `json:"action,omitempty"`
	// Args 动作参数
	Args map[string]string `json:"args,omitempty"`
	// Script Lua 脚本（渲染结果或手写内容）
	Script string `json:"script"`
	// Children 子步骤：loop 的循环体、if 的"成立"分支
	Children []JobStep `json:"children,omitempty"`
	// Else 子步骤：if 的"不成立"分支
	Else []JobStep `json:"else,omitempty"`
	// Params 步骤级入参（JSON 字符串）
	Params string `json:"params"`
}

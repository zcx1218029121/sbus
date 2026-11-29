package branch

import "trcb/logger"

// log 是本包的日志入口。
// 原先定义在 branch.go（编排运行时）里，运行时已提升为 internal/app/workflow，
// 通道实现仍在用，故保留在此。
var log = logger.WithField("Branch🤵", "Branch channel")

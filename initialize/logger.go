package initialize

import (
	"trcb/global"
	"trcb/logger"
)

func Logger() {
	logPath := "./data/gateway.log"
	if global.GVA_CONFIG.Local.LogFile != "" {
		logPath = global.GVA_CONFIG.Local.LogFile
	}
	_ = logger.Init(logger.Settings{
		Level:       global.GVA_CONFIG.Local.Log,
		Filename:    logPath,
		RollingDays: 10,
	})
}

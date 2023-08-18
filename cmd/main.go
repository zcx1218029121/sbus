package main

import (
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/logger"

	// 引入解析modbus解析驱动
	_ "trcb/mb"
	_ "trcb/p645"
)

func main() {
	_ = logger.Init(logger.Settings{
		Level:    "trace",
		Filename: "./data/gateway.log",
	})
	// 初始化配置文件
	global.GVA_VP = core.Viper()

	
	logPath := "./data/gateway.log"
	if global.GVA_CONFIG.Local.LogFile != "" {
		logPath = global.GVA_CONFIG.Local.LogFile
	}
	_ = logger.Init(logger.Settings{
		Level:    global.GVA_CONFIG.Local.Log,
		Filename: logPath,
	})
	// 初始化全局状态存储
	global.GVA_STORE = trcb.NewStatsStorage()
	global.GVA_DMS = trcb.NewDeviceModels()
	// 建立连接
	global.GVA_DS = core.BuildDevices(global.GVA_CONFIG.Devices)
	// 初始化采集器
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS)
	// 初始化 http 服务路由
	r := core.Routers()
	if global.GVA_CONFIG.Local.Port == "" {
		r.Run(":9999")
	} else {
		r.Run(global.GVA_CONFIG.Local.Port)
	}

}

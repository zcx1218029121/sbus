package main

import (
	"fmt"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/logger"
	// 引入解析modbus解析驱动
	_ "trcb/mb"
	// 引入解析645解析驱动
	_ "trcb/p645"
)
var (
	VERSION             = "NONE"
	BUILDTIME    string = "NONE"
	BUILDCOMMIT  string = "NONE"
	BUILDBRANCH  string = "NONE"
	BUILDREFNAME string = "NONE"
	GOVERSION    string = "NONE"
)

func main() {
	// banner
	fmt.Printf(banner(), VERSION, BUILDBRANCH, BUILDCOMMIT, BUILDTIME, GOVERSION)
	// 初始化配置文件
	global.GVA_VP = core.Viper()
	logPath := "./data/gateway.log"
	if global.GVA_CONFIG.Local.LogFile != "" {
		logPath = global.GVA_CONFIG.Local.LogFile
	}
	// 初始化日志
	_ = logger.Init(logger.Settings{
		Level:    global.GVA_CONFIG.Local.Log,
		Filename: logPath,
	})
	// 初始化全局状态存储
	global.GVA_STORE = trcb.NewStatsStorage()
	//创建Dms 管理器
	global.GVA_DMS = trcb.NewDeviceModels()
	// 建立连接
	global.GVA_DS = core.BuildDevices(global.GVA_CONFIG.Devices)
	// 初始化采集器
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.InitMode, global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS)
	// 初始化 http 服务路由
	r := core.Routers()
	if global.GVA_CONFIG.Local.Port == "" {
		r.Run(":9998")
	} else {
		r.Run(global.GVA_CONFIG.Local.Port)
	}

}
func banner() string {
	return `        
Version:     %s
Branch:      %s
Commit:      %s
Build Time:  %s
Go Version:  %s
		`
}

package main

import (
	"fmt"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/initialize"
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
	fmt.Printf(banner(), VERSION, BUILDBRANCH, BUILDCOMMIT, BUILDTIME, GOVERSION)
	//! 需要注意 流程启动有依赖关系 随意调换 可能导致 服务无法启动
	// 初始化变动上送屏障
	global.Barriers = trcb.NewBarriers()
	// 初始化全局状态存储
	global.GVA_STORE = trcb.NewStatsStorage()
	global.GVA_VP = core.Viper()
	initialize.Logger()
	initialize.DB()
	initialize.Execution()
	initialize.BranchChannel()
	global.GVA_DS = core.BuildDevices(global.GVA_CONFIG.Devices)
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.InitMode, global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS, global.GVA_PARAMS)
	initialize.Run()
	initialize.HttpServices()
}
func banner() string {
	return `
-------------------------------------------
 _____ ____  _    _  _____
/  ___|  _ \| |  | |/ ____|
| (___| |_) | |  | | (___
\___ \|  _ <| |  | |\___ \
____) | |_) | |__| |____) |
|_____|____/ \____/|_____/

Version:     %s
Branch:      %s
Commit:      %s
Build Time:  %s
Go Version:  %s
-------------------------------------------
		`
}

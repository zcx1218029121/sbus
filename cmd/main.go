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

	global.Barriers = trcb.NewBarriers()
	// banner
	fmt.Printf(banner(), VERSION, BUILDBRANCH, BUILDCOMMIT, BUILDTIME, GOVERSION)

	// 需要注意 流程启动有依赖关系 请勿乱调

	// 初始化配置文件
	global.GVA_VP = core.Viper()
	initialize.Logger()
	initialize.DB()
	initialize.Execution()
	initialize.BranchChannel()
	// 初始化全局状态存储
	global.GVA_STORE = trcb.NewStatsStorage()
	// 建立连接
	global.GVA_DS = core.BuildDevices(global.GVA_CONFIG.Devices)
	// 初始化采集器
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.InitMode, global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS, global.GVA_PARAMS)

	// 启动线程
	initialize.Run()

	// 启动http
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

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/initialize"
	"trcb/internal/host"

	// 引入modbus解析驱动
	_ "trcb/mb"
	// 引入645解析驱动
	_ "trcb/p645"

	"github.com/fsnotify/fsnotify"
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
	global.Exit = make(chan os.Signal, 1)
	fmt.Printf(banner(), VERSION, BUILDBRANCH, BUILDCOMMIT, BUILDTIME, GOVERSION)
	//! 需要注意 流程启动有依赖关系 随意调换 可能导致 服务无法启动
	// 初始化变动上送屏障
	global.Barriers = trcb.NewBarriers()
	// 初始化全局状态存储
	global.GVA_STORE = trcb.NewStatsStorage()
	global.GVA_VP = core.Viper()
	initialize.Logger()
	initialize.DB()
	// 安装 Lua 宿主机：脚本能力的唯一入口，替代包级全局变量
	host.Install()
	initialize.Execution()
	initialize.BranchChannel()
	global.GVA_DS = core.BuildDevices(global.GVA_CONFIG.Devices)
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.InitMode, global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS, global.GVA_PARAMS)
	global.GVA_VP.WatchConfig()
	global.GVA_VP.OnConfigChange(func(e fsnotify.Event) {
		fmt.Println("config file changed:", e.Name)
		if err := global.GVA_VP.Unmarshal(&global.GVA_CONFIG); err == nil {
			if global.GVA_DMS != nil {
				for _, dm := range global.GVA_DMS.All() {
					// 关闭设备 关闭只是结束循环 该关闭不会立刻生效 可能会有一两次的采集残留
					dm.Shutdown()
				}
			}

			global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.InitMode, global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS, global.GVA_PARAMS)
		}
	})
	initialize.Run()
	go initialize.HttpServices()
	signal.Notify(global.Exit, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-global.Exit
	fmt.Println("shutdown")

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

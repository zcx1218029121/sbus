package main

import (
	"context"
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
	_ "trcb/iec104"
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
	// 物模型配置库（权威源）；首次启动会从 config.toml 播种
	initialize.ConfigStore()
	// 安装 Lua 宿主机：脚本能力的唯一入口，替代包级全局变量
	host.Install()
	initialize.Execution()
	initialize.BranchChannel()
	// 物模型配置以数据库为准，config.toml 的 [Devices] / [Model] 只在首次播种时使用
	cfgChannels, err := global.GVA_CFGSTORE.Channels()
	if err != nil {
		panic(fmt.Errorf("读取通道配置失败: %w", err))
	}
	cfgModels, err := global.GVA_CFGSTORE.Models()
	if err != nil {
		panic(fmt.Errorf("读取物模型配置失败: %w", err))
	}
	global.GVA_DS = core.BuildDevices(cfgChannels)
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.InitMode, cfgModels, global.GVA_STORE, global.GVA_DS, global.GVA_PARAMS)
	// 配置写入服务：校验 -> 落库 -> 只重建受影响的模型
	initialize.ConfigService()
	global.GVA_VP.WatchConfig()
	global.GVA_VP.OnConfigChange(func(e fsnotify.Event) {
		fmt.Println("config file changed:", e.Name)
		if err := global.GVA_VP.Unmarshal(&global.GVA_CONFIG); err == nil {
			// 物模型配置的权威源是数据库（sqldb/config.db），
			// config.toml 的 [Devices] / [Model] 已不再热加载。
			// 修改物模型请走配置接口，或在库里改完后重启。
			fmt.Println("进程级配置已重新加载；物模型配置以数据库为准，未重建采集任务")
		}
	})
	// 局域多机协同总线（master 调度 / slave 执行 / standalone 保持单机）
	busCtx, busCancel := context.WithCancel(context.Background())
	defer busCancel()
	initialize.Bus(busCtx)

	// 任务定义与调度器（启动在 Run 里，slave 不启动）
	initialize.Jobs()

	// 上报节奏与范围（页面可改，热生效）
	initialize.ReportConfig()

	initialize.Run()
	go initialize.HttpServices()
	signal.Notify(global.Exit, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-global.Exit

	// 通知编排停止并在上限内等待在途任务，避免把执行到一半的流程切断
	initialize.Stop()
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

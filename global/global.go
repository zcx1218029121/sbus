package global

import (
	"context"
	"os"
	"sync"
	"time"
	"trcb"
	"trcb/conf"
	cfgsvc "trcb/internal/adapter/store/config"
	"trcb/internal/app/configsvc"
	"trcb/internal/app/jobs"
	"trcb/internal/app/uplink"

	"trcb/internal/bus"
	"trcb/internal/north"
	"trcb/model"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

var (
	//表计上送计时器
	GVA_METERTIME int
	// GVA_CONFIG 全局配置文件
	GVA_CONFIG *conf.Config
	//GVA_VP  viper 全局配置文件
	GVA_VP *viper.Viper
	// 全局设备状态 缓存
	GVA_STORE  trcb.StatusStorage
	GVA_DMS    trcb.DeviceModels
	GVA_DS     trcb.Devices
	GVA_PARAMS model.ParamModel
	// GVA_CFGSTORE 物模型配置库（权威源）
	GVA_CFGSTORE *cfgsvc.Store
	// GVA_CFGSVC 配置写入服务（校验 -> 落库 -> 热应用）
	GVA_CFGSVC *configsvc.Service
	// GVA_REPORTCFG 北向上报节奏与范围（热更新）
	GVA_REPORTCFG *uplink.Holder
	// GVA_JOBSTORE 任务定义存储；GVA_JOBSCHED 定时调度器
	GVA_JOBSTORE *jobs.Store
	GVA_JOBSCHED *jobs.Scheduler
	// GVA_NORTH 北向连接层（队列 / 重试 / 幂等）
	northMu   sync.RWMutex
	GVA_NORTH *north.Gateway
	// busMu 保护 GVA_BUS：总线配置可在运行时修改，需要热切换
	busMu sync.RWMutex
	// GVA_BUS 局域内多机协同总线（master / slave）
	GVA_BUS      bus.Bus
	GVA_DB       *gorm.DB
	GVA_Branchdb *gorm.DB

	GVA_CLI mqtt.Client
	GVA_API trcb.Api
	//缓存正在执行中的任务
	GVA_BACH []*model.MainBranch
	//边端登录token
	GVA_TOKEN []byte
	//边端登录DB
	GVA_USER_DB *gorm.DB

	Barriers trcb.Barriers

	LUA_PATH      string
	Timeout       time.Duration
	Execution     trcb.Execution
	BranchChannel trcb.BranchChannel
	Exit          chan os.Signal
)

// SetBus 替换当前总线实例（热切换时使用）。
func SetBus(b bus.Bus) {
	busMu.Lock()
	GVA_BUS = b
	busMu.Unlock()
}

// GetBus 取当前总线实例；未启用时为 nil。
func GetBus() bus.Bus {
	busMu.RLock()
	defer busMu.RUnlock()
	return GVA_BUS
}

// ApplyBusConfig 由装配层注入：保存总线配置后立即应用（关闭旧实例并重建）。
//
// 用函数注入而不是直接 import initialize，是为了避免
// api → initialize → core → router → api 的循环依赖。
var ApplyBusConfig func(ctx context.Context, cfg conf.Bus) error

// SetNorth 替换当前北向连接层实例（热切换时使用）。
func SetNorth(g *north.Gateway) {
	northMu.Lock()
	GVA_NORTH = g
	northMu.Unlock()
}

// GetNorth 取当前北向连接层；未启用时为 nil。
func GetNorth() *north.Gateway {
	northMu.RLock()
	defer northMu.RUnlock()
	return GVA_NORTH
}

// ApplyNorthConfig 由装配层注入：保存北向配置后立即应用（关闭旧连接并重建）。
var ApplyNorthConfig func(cfg conf.North) error

// ApplyReportConfig 由装配层注入：保存上报配置后立即生效。
var ApplyReportConfig func(s uplink.Settings) error

// ReloadNorthChannels 由装配层注入：通道/规则改动后重建北向连接。
var ReloadNorthChannels func() error

// NorthChannelStats 由装配层注入：按通道名取连接状态与投递计数。
var NorthChannelStats func(name string) (map[string]any, bool)

// UplinkReport 由装配层注入：立即执行一次上报。
//
// mode: all 全量 / changed 变化；models 仅 all 模式使用，空表示全部。
// 定时上报不再由 app 层硬编码循环，而是任务调用这个能力。
var UplinkReport func(mode string, models []string) error

// UplinkReportApp 由装配层注入：只向指定通道上报一次。
//
// 每条通道有自己的定时任务（定时捞取脚本），任务步骤调用它。
var UplinkReportApp func(name string) error

// NorthStats 由装配层注入：所有上报应用的合计统计。
//
// 多应用之后没有"单一的北向网关"了，页面顶部要的是合计。
var NorthStats func() map[string]any

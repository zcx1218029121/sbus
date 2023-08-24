package global

import (
	"trcb"
	"trcb/conf"
	"github.com/spf13/viper"
)


var (
	// GVA_CONFIG 全局配置文件
	GVA_CONFIG *conf.Config
	//GVA_VP  viper 全局配置文件
	GVA_VP *viper.Viper
	// 全局设备状态 缓存
	GVA_STORE trcb.StatusStorage
	GVA_DMS   trcb.DeviceModels
	GVA_DS    trcb.Devices
)

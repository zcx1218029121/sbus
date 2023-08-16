package global

import (
	"trcb"
	"trcb/conf"

	"github.com/spf13/viper"
)

// CONFIG_ADDRESS 配置文件默认地址
var CONFIG_ADDRESS = "config.toml"

var (
	// GVA_CONFIG 全局配置文件
	GVA_CONFIG *conf.Config
	//GVA_VP  viper 全局配置文件
	GVA_VP    *viper.Viper
	GVA_STORE trcb.StatsStorage
	GVA_DMS   trcb.DeviceModels
)

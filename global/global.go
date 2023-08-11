package global

import (
	"trcb/conf"
	"trcb/tcp"

	"github.com/spf13/viper"
)

// CONFIG_ADDRESS 配置文件默认地址
var CONFIG_ADDRESS = "config.toml"

var (
	// GVA_CONFIG 全局配置文件
	GVA_CONFIG *conf.Config

	//GVA_VP  viper 全局配置文件
	GVA_VP *viper.Viper
	// 全局 设备连接
	Clients tcp.Clients
)

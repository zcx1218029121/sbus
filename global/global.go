package global

import (
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"trcb"
	"trcb/conf"
)

// CONFIG_ADDRESS 配置文件默认地址
var CONFIG_ADDRESS = "config.toml"

var (
	// GVA_CONFIG 全局配置文件
	GVA_CONFIG *conf.Config

	// GVA_LOG 日志
	GVA_LOG *zap.Logger

	//GVA_VP  viper 全局配置文件
	GVA_VP *viper.Viper

	//本地tcp主站
	LOCAL_TCP_MASTER trcb.Server
)

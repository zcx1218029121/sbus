package core

import (
	"fmt"
	"trcb/global"

	"github.com/spf13/viper"
)

// Viper 加载配置文件
func Viper() *viper.Viper {
	v := viper.New()
	v.SetConfigFile("config.toml")
	v.AddConfigPath(".")
	v.AddConfigPath("/etc/conf")
	v.SetConfigType("toml")
	err := v.ReadInConfig()
	if err != nil {
		panic(fmt.Errorf("配置文件错误: %s", err))
	}

	err = v.Unmarshal(&global.GVA_CONFIG)
	if err != nil {
		panic(fmt.Errorf("配置文件错误: %w", err))
	}
	return v
}

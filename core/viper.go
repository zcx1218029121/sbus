package core

import (
	"fmt"
	"github.com/spf13/viper"
	"trcb/global"
)

// Viper 加载配置文件
func Viper() *viper.Viper {
	v := viper.New()
	v.SetConfigFile(global.CONFIG_ADDRESS)
	err := v.ReadInConfig()
	fmt.Println(v.AllSettings())
	if err != nil {
		panic(fmt.Errorf("配置文件错误: %s \n", err))
	}
	v.WatchConfig()
	err = v.Unmarshal(&global.GVA_CONFIG)
	if err != nil {
		panic(fmt.Errorf("配置文件错误: %w", err))
	}
	return v
}

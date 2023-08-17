package core

import (
	"encoding/json"
	"fmt"
	"trcb/global"

	"github.com/fsnotify/fsnotify"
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
	v.WatchConfig()
	v.OnConfigChange(func(e fsnotify.Event) {
		fmt.Println("config file changed:", e.Name)
		if err := v.Unmarshal(&global.GVA_CONFIG); err != nil {
			fmt.Println(err)
		}
	})
	err = v.Unmarshal(&global.GVA_CONFIG)
	if err != nil {
		panic(fmt.Errorf("配置文件错误: %w", err))
	}

	data, _ := json.Marshal(&global.GVA_CONFIG)
	println(string(data))
	return v
}

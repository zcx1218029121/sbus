package configcheck_test

import (
	"os"
	"testing"

	"trcb/conf"
	"trcb/internal/app/configcheck"

	"github.com/spf13/viper"
)

// TestShippedConfigPassesValidation 是启动门禁的配套回归测试。
//
// 启动路径是 fail-closed 的：配置有 error 就 panic、拒绝启动。
// 因此仓库里随附的 config.toml 必须始终能通过校验，
// 否则一次提交就能让所有设备起不来。
//
// 这个测试就是那道保险：改坏了配置，CI 先红，而不是现场先炸。
func TestShippedConfigPassesValidation(t *testing.T) {
	path := "../../../config.toml"
	if _, err := os.Stat(path); err != nil {
		t.Skip("仓库中没有 config.toml")
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("toml")
	if err := v.ReadInConfig(); err != nil {
		t.Fatalf("解析 config.toml: %v", err)
	}

	var cfg conf.Config
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatalf("反序列化: %v", err)
	}

	// 与运行时使用同一份已注册协议清单
	rep := configcheck.Validate(&cfg, configcheck.Options{
		Protocols: []string{"modbus", "modbus-tcp", "modbus-ASCII", "645"},
	})

	if rep.Errors > 0 {
		for _, is := range rep.Issues {
			if is.Level == configcheck.LevelError {
				t.Errorf("[%s] %s/%s %s: %s", is.Code, is.Model, is.Item, is.Field, is.Msg)
			}
		}
		t.Fatalf("随附的 config.toml 有 %d 个错误，设备将无法启动", rep.Errors)
	}

	t.Logf("随附配置校验通过：%d 个模型，%d 个告警", len(cfg.Model), rep.Warnings)
}

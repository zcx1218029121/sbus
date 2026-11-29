package initialize_test

import (
	"os"
	"path/filepath"
	"testing"

	"trcb/conf"
	"trcb/global"
	"trcb/initialize"

	"github.com/spf13/viper"
)

func loadShippedConfig(t *testing.T) *conf.Config {
	t.Helper()
	v := viper.New()
	v.SetConfigFile("../config.toml")
	v.SetConfigType("toml")
	if err := v.ReadInConfig(); err != nil {
		t.Skipf("无 config.toml: %v", err)
	}
	var cfg conf.Config
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatalf("解析: %v", err)
	}
	return &cfg
}

func initConfigStoreInTempDir(t *testing.T, cfg *conf.Config) {
	t.Helper()
	global.GVA_CONFIG = cfg
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sqldb"), 0o755); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(old) }()

	initialize.ConfigStore()
}

// 正例：仓库里修好的配置应顺利通过门禁
func TestConfigGatePassesValidConfig(t *testing.T) {
	initConfigStoreInTempDir(t, loadShippedConfig(t))
	c, m, p, err := global.GVA_CFGSTORE.Stats()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("✅ 门禁放行：%d 通道 / %d 模型 / %d 点位", c, m, p)
}

// 反例：注入一个重复点位 ID，必须 panic 且拒绝启动
func TestConfigGateRejectsInvalidConfig(t *testing.T) {
	cfg := loadShippedConfig(t)
	// 复制某个模型的第一个点位，制造重复 ID
	done := false
	for mid, m := range cfg.Model {
		if len(m.Points) == 0 {
			continue
		}
		m.Points = append(m.Points, m.Points[0])
		cfg.Model[mid] = m
		done = true
		break
	}
	if !done {
		t.Skip("没有可用点位")
	}

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("坏配置没有被拦截，进程本应启动失败")
		}
		msg, _ := r.(error)
		if msg == nil {
			t.Fatalf("panic 内容不是 error: %v", r)
		}
		t.Logf("✅ 门禁拦截成功，panic 内容:\n%s", msg.Error())
	}()

	initConfigStoreInTempDir(t, cfg)
}

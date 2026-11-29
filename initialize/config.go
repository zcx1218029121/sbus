package initialize

import (
	"fmt"
	"log"
	"os"
	"strings"

	"trcb"
	"trcb/conf"
	"trcb/global"
	cfgsvc "trcb/internal/adapter/store/config"
	"trcb/internal/app/configcheck"
	"trcb/logger"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

var cfgLog = logger.WithField("Config📦", "物模型配置")

// skipCheckEnv 是紧急逃生阀。默认关闭，即默认强校验、坏配置拒绝启动。
//
// 之所以保留它：边缘设备一旦因为误判配置而起不来，现场无法重新编译，
// 只能远程运维。设置为 "1" 可跳过门禁（但会把错误打进日志）。
const skipCheckEnv = "SBUS_SKIP_CONFIG_CHECK"

// ConfigStore 打开物模型配置库并执行强校验。
//
// 数据库是唯一权威源。启动顺序被刻意设计成 fail-closed：
//
//  1. 未播种过 -> 先校验 config.toml 的 [Devices] / [Model]，
//     有错误直接 panic，绝不把坏配置写进权威库。
//  2. 播种（幂等，只做一次）。
//  3. 校验库里的权威配置，有错误直接 panic。
//
// 任何一步校验失败，进程都不会带着残缺配置继续跑——
// 因为"某个点位一直是 0"这种故障在现场极难定位，不如启动即失败。
func ConfigStore() {
	newLogger := glogger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		glogger.Config{IgnoreRecordNotFoundError: true},
	)

	db, err := gorm.Open(sqlite.Open("sqldb/config.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(fmt.Errorf("打开物模型配置库失败: %w", err))
	}
	// 配置库会被写接口与后台任务同时访问，必须开 WAL
	if err := db.Exec("PRAGMA journal_mode=WAL;").Error; err != nil {
		cfgLog.Warnf("开启 WAL 失败，并发写可能锁库: %v", err)
	}
	if err := db.Exec("PRAGMA busy_timeout = 5000;").Error; err != nil {
		cfgLog.Warnf("设置 busy_timeout 失败: %v", err)
	}

	store, err := cfgsvc.Open(db)
	if err != nil {
		panic(fmt.Errorf("初始化物模型配置表失败: %w", err))
	}
	global.GVA_CFGSTORE = store

	seeded, err := store.Seeded()
	if err != nil {
		panic(fmt.Errorf("查询播种状态失败: %w", err))
	}

	// 1. 播种前校验源配置
	if !seeded {
		if err := strictCheck(tomlConfig(global.GVA_CONFIG), "config.toml"); err != nil {
			panic(err)
		}
	}

	// 2. 播种
	rep, err := store.Seed(global.GVA_CONFIG)
	if err != nil {
		panic(fmt.Errorf("物模型配置播种失败: %w", err))
	}
	if rep.Seeded {
		cfgLog.Infof("已从 config.toml 播种物模型配置: %d 通道 / %d 模型 / %d 点位",
			rep.Channels, rep.Models, rep.Points)
	}

	// 3. 校验库里的权威配置
	if err := strictCheck(storedConfig(store), "sqldb/config.db"); err != nil {
		panic(err)
	}

	c, m, p, err := store.Stats()
	if err == nil {
		cfgLog.Infof("当前生效配置: %d 通道 / %d 模型 / %d 点位（权威源: sqldb/config.db）", c, m, p)
	}
}

// tomlConfig 从进程配置中取出与物模型相关的部分。
func tomlConfig(cfg *conf.Config) *conf.Config {
	if cfg == nil {
		return &conf.Config{}
	}
	return &conf.Config{
		Devices: cfg.Devices,
		Model:   cfg.Model,
		Full:    cfg.Full,
	}
}

// storedConfig 从数据库取出权威配置。
func storedConfig(store *cfgsvc.Store) *conf.Config {
	out := &conf.Config{Full: global.GVA_CONFIG.Full}
	if chans, err := store.Channels(); err == nil {
		out.Devices = chans
	} else {
		panic(fmt.Errorf("读取通道配置失败: %w", err))
	}
	if models, err := store.Models(); err == nil {
		out.Model = models
	} else {
		panic(fmt.Errorf("读取物模型配置失败: %w", err))
	}
	return out
}

// strictCheck 强校验：有 error 就返回错误（调用方 panic）。
//
// 警告不阻断启动，只记日志。
func strictCheck(cfg *conf.Config, source string) error {
	rep := configcheck.Validate(cfg, configcheck.Options{
		Protocols: trcb.Supportprotocols(),
	})

	if rep.Warnings > 0 {
		cfgLog.Warnf("%s: %d 个告警（不阻断启动）", source, rep.Warnings)
		logIssues(rep, configcheck.LevelWarn)
	}

	if rep.Errors == 0 {
		cfgLog.Infof("%s 配置校验通过", source)
		return nil
	}

	if os.Getenv(skipCheckEnv) == "1" {
		cfgLog.Errorf("%s 配置校验失败（%d 个错误），但 %s=1，继续启动", source, rep.Errors, skipCheckEnv)
		logIssues(rep, configcheck.LevelError)
		return nil
	}

	return &invalidConfigError{source: source, report: rep}
}

func logIssues(rep configcheck.Report, level configcheck.Level) {
	const maxLog = 20
	n := 0
	for _, is := range rep.Issues {
		if is.Level != level {
			continue
		}
		if n >= maxLog {
			cfgLog.Warnf("  … 其余明细请查看 GET /api/sys/validate")
			break
		}
		n++
		cfgLog.Warnf("  [%s] %s %s/%s: %s", is.Level, is.Code, is.Model, is.Item, is.Msg)
	}
}

// invalidConfigError 把校验结果整理成可直接阅读的启动失败原因。
type invalidConfigError struct {
	source string
	report configcheck.Report
}

func (e *invalidConfigError) Error() string {
	var b strings.Builder

	fmt.Fprintf(&b, "物模型配置校验失败（%s）：%d 个错误，%d 个告警\n",
		e.source, e.report.Errors, e.report.Warnings)

	const maxShow = 20
	shown := 0
	for _, is := range e.report.Issues {
		if is.Level != configcheck.LevelError {
			continue
		}
		if shown >= maxShow {
			fmt.Fprintf(&b, "  … 其余 %d 个错误已省略\n", e.report.Errors-maxShow)
			break
		}
		shown++
		where := is.Model
		if is.Item != "" {
			where += "/" + is.Item
		}
		if where == "" {
			where = "-"
		}
		fmt.Fprintf(&b, "  [%s] %s  %s  %s\n", is.Code, where, is.Field, is.Msg)
	}

	fmt.Fprintf(&b, "\n请修正上述配置后重启。\n")
	fmt.Fprintf(&b, "  权威源: sqldb/config.db（首次启动时会从 config.toml 播种）\n")
	fmt.Fprintf(&b, "  明细接口: GET /api/sys/validate\n")
	fmt.Fprintf(&b, "  紧急逃生: %s=1 可跳过本次校验\n", skipCheckEnv)
	return b.String()
}

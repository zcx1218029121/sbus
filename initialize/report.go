package initialize

import (
	"encoding/json"
	"errors"

	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/internal/app/uplink"
	"trcb/logger"
)

var reportLog = logger.WithField("Report📤", "装配")

// ReportConfig 装载上报配置。库里没有时用 config.toml 播种一次。
func ReportConfig() {
	global.GVA_REPORTCFG = uplink.NewHolder(uplink.Settings{
		FullIntervalSec:   global.GVA_CONFIG.Full.Interval,
		FullModels:        append([]string(nil), global.GVA_CONFIG.Full.Model...),
		ChangeIntervalSec: global.GVA_CONFIG.Mqtt.Interval,
	})

	// 供接口层调用：改完即时生效
	global.ApplyReportConfig = ApplyReportConfig

	if global.GVA_CFGSTORE == nil {
		return
	}

	rc, err := global.GVA_CFGSTORE.ReportConfig()
	if err == nil {
		var models []string
		_ = json.Unmarshal([]byte(rc.FullModels), &models)
		global.GVA_REPORTCFG.Set(uplink.Settings{
			FullIntervalSec:   rc.FullIntervalSec,
			FullModels:        models,
			ChangeIntervalSec: rc.ChangeIntervalSec,
			Script:            rc.Script,
		})
		reportLog.Infof("上报配置已加载：全量 %d 秒（%d 个模型），变化 %d 秒",
			rc.FullIntervalSec, len(models), rc.ChangeIntervalSec)
		return
	}
	if !errors.Is(err, cfgsql.ErrReportConfigNotFound) {
		reportLog.Errorf("读取上报配置失败，沿用 config.toml: %v", err)
		return
	}

	if err := ApplyReportConfig(global.GVA_REPORTCFG.Get()); err != nil {
		reportLog.Errorf("播种上报配置失败: %v", err)
	} else {
		reportLog.Infof("上报配置已从 config.toml 播种到数据库")
	}
}

// ApplyReportConfig 保存并立即生效。
func ApplyReportConfig(s uplink.Settings) error {
	raw, err := json.Marshal(s.FullModels)
	if err != nil {
		return err
	}
	if global.GVA_CFGSTORE != nil {
		if err := global.GVA_CFGSTORE.SaveReportConfig(cfgsql.ReportConfig{
			FullIntervalSec:   s.FullIntervalSec,
			FullModels:        string(raw),
			ChangeIntervalSec: s.ChangeIntervalSec,
			Script:            s.Script,
		}); err != nil {
			return err
		}
	}
	if global.GVA_REPORTCFG != nil {
		global.GVA_REPORTCFG.Set(s)
	}
	// 节奏的实际执行者是两个内置任务，改配置要同步过去
	syncReportJobs(s.FullIntervalSec, s.ChangeIntervalSec)
	return nil
}

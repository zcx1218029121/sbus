package initialize

import (
	"encoding/json"
	"time"

	"trcb/global"
	"trcb/internal/app/uplink"
	"trcb/model"
)

// 内置的两个上报任务名。定时上报不再是 app 层的循环，而是任务。
const (
	jobNameReportAll     = "系统·全量上报"
	jobNameReportChanged = "系统·变化上报"
)

// reportStep 生成一个"上报"步骤。
func reportStep(action string, args map[string]string) model.JobStep {
	return model.JobStep{
		Des:    "local",
		Action: "report",
		Args:   args,
		Script: scriptForReport(args),
	}
}

// scriptForReport 按动作模板生成脚本。
//
// 与低手模式在前端生成的是同一段代码：任务执行时只认 Script。
func scriptForReport(args map[string]string) string {
	mode := args["mode"]
	if mode == "" {
		mode = uplink.ModeAll
	}
	models := args["models"]
	return `local ok, err = ctx.report("` + mode + `", "` + models + `")
if err ~= nil then
  return resp.fail("上报失败: " .. tostring(err))
end
return resp.ok()`
}

// ensureReportJobs 首次启动时播种两个上报任务；已存在的不动。
//
// 为什么改成任务：上报节奏本来就是"什么时候做什么"，和别的业务动作同类。
// 放在 app 层硬编码两个循环，等于把调度逻辑劈成两套。
func ensureReportJobs() {
	if global.GVA_JOBSTORE == nil {
		return
	}
	cfg := uplink.Settings{}
	if global.GVA_REPORTCFG != nil {
		cfg = global.GVA_REPORTCFG.Get()
	}

	ensureOneReportJob(jobNameReportAll, uplink.ModeAll, int(cfg.FullIntervalSec))
	ensureOneReportJob(jobNameReportChanged, uplink.ModeChanged, int(cfg.ChangeIntervalSec))
}

func ensureOneReportJob(name, mode string, interval int) {
	if _, err := global.GVA_JOBSTORE.ByName(name); err == nil {
		return // 已有，交给用户自己改
	}

	steps := []model.JobStep{reportStep(mode, map[string]string{"mode": mode})}
	raw, _ := json.Marshal(steps)

	// 间隔 0 表示"停用上报"，但任务本身要建出来，页面上能看见也能改
	enabled := interval > 0
	if interval < 1 {
		interval = 5
	}

	job := &model.Job{
		Name:        name,
		Steps:       string(raw),
		Trigger:     "interval",
		IntervalSec: interval,
		Enabled:     enabled,
		MaxRetry:    0,
	}
	if err := global.GVA_JOBSTORE.Save(job, time.Now()); err != nil {
		reportLog.Errorf("播种上报任务 %s 失败: %v", name, err)
		return
	}
	reportLog.Infof("已建上报任务：%s（每 %d 秒）", name, interval)
}

// syncReportJobs 把上报节奏的改动同步到两个内置任务。
//
// 页面上改间隔，实际改的是这两个任务的 IntervalSec/Enabled。
func syncReportJobs(full, changed uint) {
	if global.GVA_JOBSTORE == nil {
		return
	}
	apply := func(name string, interval uint, mode string) {
		job, err := global.GVA_JOBSTORE.ByName(name)
		if err != nil {
			// 没有就建一个（例如用户删过）
			ensureOneReportJob(name, mode, int(interval))
			return
		}
		if interval < 1 {
			// 0 表示停用：保留原间隔，只关开关
			job.Enabled = false
		} else {
			job.IntervalSec = int(interval)
			job.Enabled = true
		}
		if job.Trigger != "interval" {
			job.Trigger = "interval"
		}
		if err := global.GVA_JOBSTORE.Save(&job, time.Now()); err != nil {
			reportLog.Errorf("同步上报任务 %s 失败: %v", name, err)
		}
	}
	apply(jobNameReportAll, full, uplink.ModeAll)
	apply(jobNameReportChanged, changed, uplink.ModeChanged)
}

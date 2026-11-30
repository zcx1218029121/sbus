package initialize

import (
	"encoding/json"
	"strings"
	"time"

	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"
	"trcb/model"
)

// reportJobName 一条通道对应的上报任务名。
//
// 上报是"这个 app 自己的定时捞取脚本"：通道 + 间隔 + 脚本 = 一个应用。
func reportJobName(channel string) string { return "上报·" + channel }

// ensureChannelJob 为通道建/改它的上报任务；间隔 0 表示不自动上报。
func ensureChannelJob(c cfgsql.NorthChannel) {
	if global.GVA_JOBSTORE == nil {
		return
	}

	name := reportJobName(c.Name)
	job, err := global.GVA_JOBSTORE.ByName(name)

	interval := int(c.ReportIntervalSec)
	if interval < 0 {
		interval = 0
	}
	enabled := c.Enabled && interval > 0

	if err != nil {
		// 还没有：按需建一个
		if interval < 1 {
			return
		}
		steps := []model.JobStep{{
			Des:    "local",
			Action: "report",
			Args:   map[string]string{"channel": c.Name},
			Script: `local ok, err = ctx.reportApp("` + c.Name + `")
if err ~= nil then
  return resp.fail("上报失败: " .. tostring(err))
end
return resp.ok()`,
		}}
		raw, _ := json.Marshal(steps)

		job := &model.Job{
			Name:        name,
			Steps:       string(raw),
			Trigger:     "interval",
			IntervalSec: interval,
			Enabled:     enabled,
			MaxRetry:    0,
			Silent:      true,
		}
		if err := global.GVA_JOBSTORE.Save(job, time.Now()); err != nil {
			reportLog.Errorf("建通道上报任务 %s 失败: %v", name, err)
			return
		}
		reportLog.Infof("已建通道上报任务：%s（每 %d 秒）", name, interval)
		return
	}

	// 已有：同步间隔与启停，不覆盖步骤（用户可能改过）
	if interval >= 1 {
		job.IntervalSec = interval
	}
	job.Trigger = "interval"
	job.Enabled = enabled
	job.Silent = true
	if err := global.GVA_JOBSTORE.Save(&job, time.Now()); err != nil {
		reportLog.Errorf("同步通道上报任务 %s 失败: %v", name, err)
	}
}

// dropChannelJob 通道删除/关闭时停掉它的上报任务。
func dropChannelJob(name string) {
	if global.GVA_JOBSTORE == nil {
		return
	}
	jobName := reportJobName(name)
	job, err := global.GVA_JOBSTORE.ByName(jobName)
	if err != nil {
		return
	}
	if !job.Enabled {
		return
	}
	job.Enabled = false
	if err := global.GVA_JOBSTORE.Save(&job, time.Now()); err != nil {
		reportLog.Errorf("停用通道上报任务 %s 失败: %v", jobName, err)
	}
}

// stopMissingChannelJobs 停掉已不存在通道的上报任务。
func stopMissingChannelJobs(channels []cfgsql.NorthChannel) {
	if global.GVA_JOBSTORE == nil {
		return
	}
	alive := make(map[string]bool, len(channels))
	for _, c := range channels {
		alive[c.Name] = true
	}

	jobs, err := global.GVA_JOBSTORE.List()
	if err != nil {
		return
	}
	for _, j := range jobs {
		if !strings.HasPrefix(j.Name, "上报·") {
			continue
		}
		ch := strings.TrimPrefix(j.Name, "上报·")
		if alive[ch] || !j.Enabled {
			continue
		}
		j.Enabled = false
		if err := global.GVA_JOBSTORE.Save(&j, time.Now()); err != nil {
			reportLog.Errorf("停用遗留上报任务 %s 失败: %v", j.Name, err)
		}
	}
}

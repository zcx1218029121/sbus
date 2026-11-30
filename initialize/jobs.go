package initialize

import (
	"time"
	"trcb/global"
	"trcb/internal/app/jobs"
	"trcb/internal/seam"
	"trcb/logger"
)

// Jobs 装配任务定义与调度器。
//
// 这里只建对象，不启动调度：slave 不跑编排，也就不该生成执行记录。
// 启动放在 initialize.Run() 里，与编排引擎同生共死。
func Jobs() {
	store, err := jobs.NewStore(global.GVA_Branchdb)
	if err != nil {
		logger.Errorf("任务定义存储初始化失败: %v", err)
		return
	}
	global.GVA_JOBSTORE = store
	global.GVA_JOBSCHED = jobs.NewScheduler(store, global.GVA_Branchdb, 0)

	// 定时上报做成任务，不再由 app 层跑循环
	ensureReportJobs()

	// 接缝脚本可以按名字触发任务：协议帧 -> 一次可编排的控制
	seam.SetJobRunner(func(name string, params map[string]any) (string, error) {
		return global.GVA_JOBSCHED.TriggerByName(name, params)
	})

	// 请求/应答型入站：触发后等执行结果，再交回脚本
	seam.SetJobWaiter(func(name string, params map[string]any, timeout time.Duration) (map[string]any, error) {
		start := time.Now()
		seq, err := global.GVA_JOBSCHED.TriggerByName(name, params)
		if err != nil {
			logger.Errorf("入站脚本触发任务失败 name=%s: %v", name, err)
			return nil, err
		}

		mb, err := global.GVA_JOBSCHED.WaitRun(seq, timeout)
		if err != nil {
			logger.Warnf("入站脚本等待任务超时 name=%s seq=%s 等了 %s",
				name, seq, time.Since(start).Round(time.Millisecond))
			return map[string]any{"seq": seq, "done": false}, err
		}

		logger.Infof("入站脚本等待任务完成 name=%s seq=%s code=%d 耗时=%s",
			name, seq, mb.Code, time.Since(start).Round(time.Millisecond))
		return map[string]any{
			"seq":  seq,
			"done": mb.Done,
			"code": float64(mb.Code),
		}, nil
	})
}

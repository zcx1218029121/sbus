package initialize

import (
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

	// 接缝脚本可以按名字触发任务：协议帧 -> 一次可编排的控制
	seam.SetJobRunner(func(name string, params map[string]any) (string, error) {
		return global.GVA_JOBSCHED.TriggerByName(name, params)
	})
}

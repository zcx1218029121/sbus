package initialize

import (
	"context"
	"os"
	"time"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/internal/app/uplink"
	"trcb/internal/app/workflow"
	"trcb/internal/branch"
	"trcb/internal/bus"
	"trcb/internal/host"
	"trcb/logger"
)

// 运行期可取消的上下文：进程退出时用它通知各循环停手。
var (
	runCtx    context.Context
	runCancel context.CancelFunc
	runEngine *workflow.Engine
)

var Log = logger.WithField("Runing🤵", "协程管理器")

func Run() {
	runCtx, runCancel = context.WithCancel(context.Background())

	// 编排运行时：只负责把 Lua 流程跑起来，不承载业务序列
	//
	// 步骤执行器：master 走总线路由（Des 决定本地还是远端节点），
	// slave / standalone 仍然直接本地执行。
	exec := global.Execution

	switch b := global.GetBus().(type) {
	case *bus.Hub:
		// 总线模式下本地步骤一律进程内执行：
		// BranchMannager.Type 是旧的"本地 / 远端"全局开关，已被总线的
		// 逐步 Des 路由取代。继续用它会让 Des=local 的步骤被当成远端 URL 发出去。
		local := branch.NewExecution(0, global.Timeout)
		exec = bus.NewRouter(local, b, global.Timeout)
		Log.Infof("编排步骤执行器已接入总线路由")
	case *bus.Agent:
		// slave 只做南向：不跑调度，也不跑北向上报。
		//
		// 北向由 master 统一承担 —— 采集数据经总线汇总到 master，
		// 再由 master 的同一套上报循环送出。slave 若也上报，数据会重复。
		// master 不可用时北向自然中断，这正是"微网环境不可用"的语义。
		_ = b
		Log.Infof("当前是总线 slave：只做南向采集与执行，编排与北向上报由 master 承担")
		return
	}

	// 任务调度：按任务定义的触发方式生成执行记录（不经过北向下发通道）
	if global.GVA_JOBSCHED != nil {
		global.GVA_JOBSCHED.Start(runCtx)
	}

	engine := workflow.NewEngine(global.GVA_Branchdb, global.BranchChannel, exec, workflow.Options{
		// 原实现：Local.Log != "debug" 时上送前清空脚本正文
		KeepScripts: global.GVA_CONFIG.Local.Log == "debug",
		OnRestart: func() {
			global.Exit <- os.Interrupt
		},
	})
	// 让 Lua 的 getBachAll 看到在途任务，替代原来的 global.GVA_BACH
	host.BindActiveRuns(engine.ActiveRuns)
	runEngine = engine

	// 上行数据面：触发 / 组装 / 选通道 都在 app 层，这里只接线
	up := newUplink()

	// 上报不再单独跑循环：全量/变化都由任务调用 ctx.report 触发
	_ = up

	runWithName(map[string]func(){
		"充电检查  ": core.ChargeCheck,
		"分支调度器 ": func() { engine.Start(runCtx) },
	})
}

func runWithName(workTabel map[string]func()) {
	for name, task := range workTabel {
		Log.Infof("%s 启动成功 ✅", name)
		go task()
	}
}

// newUplink 装配上行数据面。
//
// 触发、组装、选通道都在 internal/app/uplink 里；这里只负责把
// "当前北向通道"和"采集数据来源"接进去。
func newUplink() *uplink.Pipeline {
	barrier := func(list []*trcb.Model) []*trcb.Model { return list }
	if global.Barriers != nil {
		barrier = global.Barriers.Filter
	}

	opt := uplink.Options{
		Settings: global.GVA_REPORTCFG,
		Router:   uplink.SingleRouter{Sink: NorthSink()},
		Source:   global.GVA_STORE,
		Gid:      global.GVA_CONFIG.Local.Number,
		Barrier:  barrier,
		Logger:   Log,
	}

	p := uplink.New(opt)

	// 有通道自带上报脚本时，组装按通道分发；否则整体走全局组装。
	if northFan != nil {
		fan := northFan
		p.SetFanout(func(models []*trcb.Model) error {
			return fan.report(models, p.Assemble)
		})
	}

	// 上报能力交给脚本：每条通道的定时任务调 reportApp(通道名)，
	// 全局 report() 仍保留给"一次性手动上报"的场景。
	global.UplinkReport = func(mode string, models []string) error {
		if mode == uplink.ModeChanged {
			return p.ReportChanged()
		}
		return p.ReportAll(models)
	}
	if northFan != nil {
		fan := northFan
		global.UplinkReportApp = func(name string) error {
			return fan.reportOne(name, p.Assemble)
		}
	}

	return p
}

// Stop 停止编排与上报：不再接新任务，并在上限内等待在途任务跑完。
//
// 退出时直接 return 会把执行到一半的流程硬切断——写点位只写了一半、
// 或者结果没来得及落库，重启后状态就对不上。这里给在途任务一个收尾窗口。
func Stop() {
	if runCancel != nil {
		runCancel()
	}
	if runEngine != nil {
		if runEngine.WaitTimeout(10 * time.Second) {
			Log.Infof("在途任务已全部结束，可以退出")
		} else {
			Log.Warnf("仍有在途任务未结束，超时退出")
		}
	}
}

package initialize

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/internal/app/reportcfg"
	"trcb/internal/app/workflow"
	"trcb/internal/branch"
	"trcb/internal/bus"
	"trcb/internal/host"
	"trcb/internal/north"
	"trcb/logger"
	"trcb/model"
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

	runWithName(map[string]func(){
		"充电检查  ": core.ChargeCheck,
		"分支调度器 ": func() { engine.Start(runCtx) },
		"全量数据上报": ReportPoint,
		"数据变动上送": ReportOnChange,
	})
}

func runWithName(workTabel map[string]func()) {
	for name, task := range workTabel {
		Log.Infof("%s 启动成功 ✅", name)
		go task()
	}
}

func ReportPoint() {
	for {
		// 每轮重读配置：页面改了间隔或模型范围，下一轮就生效
		s := reportSettings()

		for _, id := range s.FullModels {
			data, ok := global.GVA_STORE.Get(id)
			if !ok {
				continue
			}
			if handled, err := reportWithScript([]*trcb.Model{data}); handled {
				if err != nil {
					Log.Error(err.Error())
				}
				continue
			}
			if err := report(filter([]*trcb.Model{data})); err != nil {
				Log.Error(err.Error())
			}
		}

		// 0 表示暂停全量上报，但仍要定期检查配置是否被打开
		interval := s.FullIntervalSec
		if interval == 0 {
			interval = 1
		}
		waitConfig(interval, func(x reportcfg.Settings) uint { return x.FullIntervalSec })
	}
}

// waitConfig 等待 seconds 秒，期间每秒检查一次配置。
//
// 直接 time.Sleep 的问题：把间隔从 60 秒改小之后要等满 60 秒才生效，
// 页面上的"改完立即生效"就成了空话。分片等待让改动立刻打断本轮。
//
// 返回 true 表示等待期间配置变了（调用方应重新开始本轮）。
func waitConfig(seconds uint, pick func(reportcfg.Settings) uint) bool {
	for elapsed := uint(0); elapsed < seconds; elapsed++ {
		time.Sleep(time.Second)
		if pick(reportSettings()) != seconds {
			return true
		}
	}
	return false
}

// reportWithScript 配了上报报文脚本时，用脚本从原始采集值组装报文。
//
// handled=false 表示没配脚本，调用方走内置的固定格式（cleaning）。
//
// 内置格式会把点位 ID 压成序号、丢掉 meta；平台字段一旦不是那个形状，
// 就只能在出站适配里对着序号猜。脚本拿到的是原始读数，可以直接映射。
func reportWithScript(models []*trcb.Model) (handled bool, err error) {
	s := reportSettings()
	if strings.TrimSpace(s.Script) == "" {
		return false, nil
	}

	msgs, err := north.AssembleReport(s.Script, models, global.GVA_CONFIG.Local.Number)
	if err != nil {
		return true, err
	}
	for _, m := range msgs {
		if m.Topic != "" {
			if tp, ok := global.BranchChannel.(interface {
				PublishTo(string, []byte) error
			}); ok {
				if err := tp.PublishTo(m.Topic, m.Payload); err != nil {
					return true, err
				}
				continue
			}
		}
		if err := global.BranchChannel.Publish(m.Payload); err != nil {
			return true, err
		}
	}
	return true, nil
}

// reportSettings 当前上报配置；未装配时退回 config.toml。
func reportSettings() reportcfg.Settings {
	if global.GVA_REPORTCFG != nil {
		return global.GVA_REPORTCFG.Get()
	}
	return reportcfg.Settings{
		FullIntervalSec:   global.GVA_CONFIG.Full.Interval,
		FullModels:        global.GVA_CONFIG.Full.Model,
		ChangeIntervalSec: global.GVA_CONFIG.Mqtt.Interval,
	}
}

func ReportOnChange() {
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	for {
		s := reportSettings()
		if s.ChangeIntervalSec == 0 {
			// 关闭变化上报：低频检查配置，避免空转
			time.Sleep(time.Second)
			continue
		}

		// 配置在等待期间被改过就重新开始，否则到点上报
		if waitConfig(s.ChangeIntervalSec, func(x reportcfg.Settings) uint { return x.ChangeIntervalSec }) {
			continue
		}

		select {
		case <-ctx.Done():
			return
		default:
		}

		// 全量上报的模型不参与变化上报，避免重复
		ignoreMap := make(map[string]bool, len(s.FullModels))
		for _, p := range s.FullModels {
			ignoreMap[p] = true
		}

		shouldReport := filterAndCleanData(ignoreMap)
		if len(shouldReport) == 0 {
			continue
		}
		wg.Add(1)
		go func(list []*trcb.Model) {
			defer wg.Done()
			if handled, err := reportWithScript(list); handled {
				if err != nil {
					Log.Printf("Error reporting data: %v", err)
				}
				return
			}
			if err := report(list); err != nil {
				Log.Printf("Error reporting data: %v", err)
			}
		}(shouldReport)
	}
}
func filterAndCleanData(ignoreMap map[string]bool) []*trcb.Model {
	reportValue := global.GVA_STORE.All()
	shouldReport := make([]*trcb.Model, 0)
	for _, v := range reportValue {
		if _, ignore := ignoreMap[v.ID]; !ignore {
			if len(v.Points) > 0 {
				shouldReport = append(shouldReport, v)
			}

		}
	}
	return global.Barriers.Filter(shouldReport)
}

func report(res any) error {
	req, err := json.Marshal(res)
	if err != nil {
		return err
	}
	err = global.BranchChannel.Publish(req)
	if err != nil {
		return err
	}
	return nil
}
func filter(md []*trcb.Model) *model.Repost {
	for _, m := range md {
		var needPoint []trcb.Point
		for _, p := range m.Points {
			if p.Er {
				needPoint = append(needPoint, p)
			}
		}
		m.Points = needPoint
	}
	//数据清洗
	resp := cleaning(md)
	return resp
}

// 数据清洗
func cleaning(md []*trcb.Model) *model.Repost {
	gmap := groupData(md)
	result := cleanGroupedData(gmap)
	respt := model.Repost{
		Gid:   global.GVA_CONFIG.Local.Number,
		GTime: time.Now(),
		Data:  result,
	}
	return &respt
}
func groupData(models []*trcb.Model) map[string]map[string][]trcb.Point {
	grouped := make(map[string]map[string][]trcb.Point)
	for _, model := range models {
		for _, point := range model.Points {
			if point.Er {
				typeKey := point.Meta["type"]     // 从map 中获取type 值
				deviceKey := point.Meta["device"] //从map 中获取device值
				if _, ok := grouped[typeKey]; !ok {
					grouped[typeKey] = make(map[string][]trcb.Point)
				}
				grouped[typeKey][deviceKey] = append(grouped[typeKey][deviceKey], point)
			}
		}
	}
	return grouped
}

func cleanGroupedData(groupedData map[string]map[string][]trcb.Point) []model.DataAll {
	var result []model.DataAll
	for _, points := range groupedData {
		// 构建 Data 结构体
		for key, point := range points {
			// 构建 PArrys 切片
			var pArrys []model.PArrys
			num := 0
			for _, p := range point {
				pArrys = append(pArrys, model.PArrys{
					ID:     int16(num),
					TData:  p.Name,
					Type:   model.Type(p.Type),
					Name:   p.Des,
					StrVal: p.StrValue,
					Val:    p.Value,
				})
				num++
			}
			num = 0
			name := ""          // 默认为空
			if len(point) > 0 { // 检查数组是否为空
				name = point[0].Meta["g"]
			}
			result = append(result, model.DataAll{
				ID:     key,
				Name:   name,
				Points: pArrys,
			})
		}
	}
	return result
}

// Stop 停止编排：不再接新任务，并在上限内等待在途任务跑完。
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

package initialize

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"time"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/internal/app/workflow"
	"trcb/internal/branch"
	"trcb/internal/bus"
	"trcb/internal/host"
	"trcb/logger"
	"trcb/model"
)

var Log = logger.WithField("Runing🤵", "协程管理器")

func Run() {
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
		global.GVA_JOBSCHED.Start(context.Background())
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

	runWithName(map[string]func(){
		"充电检查  ": core.ChargeCheck,
		"分支调度器 ": func() { engine.Start(context.Background()) },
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
		for _, id := range global.GVA_CONFIG.Full.Model {
			data, ok := global.GVA_STORE.Get(id)
			if ok {
				err := report(filter([]*trcb.Model{data}))
				if err != nil {
					Log.Error(err.Error())
				}
			}
		}
		time.Sleep(time.Duration(global.GVA_CONFIG.Full.Interval) * time.Second)
	}
}

func ReportOnChange() {
	// 使用map存储忽略的采集点ID以优化查找性能
	ignoreMap := make(map[string]bool)
	for _, p := range global.GVA_CONFIG.Full.Model {
		ignoreMap[p] = true
	}
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if global.GVA_CONFIG.Mqtt.Interval <= 0 {
		return
	}
	ticker := time.NewTicker(time.Duration(global.GVA_CONFIG.Mqtt.Interval) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			shouldReport := filterAndCleanData(ignoreMap)
			if len(shouldReport) > 0 {
				wg.Add(1)
				go func(shouldReport []*trcb.Model) {
					defer wg.Done()

					if err := report(shouldReport); err != nil {
						Log.Printf("Error reporting data: %v", err)
					}

				}(shouldReport)
			}
		}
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

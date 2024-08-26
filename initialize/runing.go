package initialize

import (
	"context"
	"encoding/json"
	"sync"
	"time"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/internal/branch"
	"trcb/logger"
	"trcb/model"
)

var Log = logger.WithField("Runing🤵", "协程管理器")





func Run() {
	runWithName(map[string]func(){
		"充电检查  ": core.ChargeCheck,
		"分支调度器 ": branch.NewBranchMannager(global.GVA_Branchdb, global.BranchChannel, global.Execution).Start,
		"全量数据上报": ReportPoint,
		"数据变动上送": ReportOnChange,
	})
}





func runWithName(workTabel map[string]func()) {
	for name, task := range workTabel {
		Log.Infof("%s 启动", name)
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
					r := cleaning(shouldReport)
					if r.Data != nil {
						if err := report(cleaning(shouldReport)); err != nil {
							Log.Printf("Error reporting data: %v", err)
						}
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
			if point.Er  {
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

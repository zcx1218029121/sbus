package core

import (
	"encoding/json"
	"strconv"
	"time"
	"trcb"
	"trcb/global"
	"trcb/model"
)

func ReportPoint() {
	for {
		params, err := global.GVA_PARAMS.GetParam("Interval")
		if err == nil {
			v, err := strconv.Atoi(params.Value)
			if err == nil {
				time.Sleep(time.Duration(v) * time.Second)
			} else {
				time.Sleep(time.Duration(global.GVA_CONFIG.Mqtt.Interval) * time.Second)
			}
		} else {
			time.Sleep(time.Duration(global.GVA_CONFIG.Mqtt.Interval) * time.Second)
		}
		err = report(filter(global.GVA_STORE.All()))
		if err != nil {
			log.Error(err.Error())
		}
	}
}
func ReportParams() {
	for {
		params, err := global.GVA_PARAMS.GetParam("paramsInterval")
		if err == nil {
			v, err := strconv.Atoi(params.Value)
			if err == nil {
				time.Sleep(time.Duration(v) * time.Second)
			} else {
				time.Sleep(10 * time.Minute)
			}
		} else {
			time.Sleep(10 * time.Minute)
		}
		ps, err := global.GVA_PARAMS.GetParams()
		if err != nil {
			log.Error(err)
			continue
		}
		paramsModel := &trcb.Model{Name: "params", ID: "params"}
		for _, p := range ps {
			paramsModel.Points = append(paramsModel.Points, trcb.Point{ID: p.Key, StrValue: p.Value})
		}
		err = report([]*trcb.Model{paramsModel})
		if err != nil {
			log.Error(err.Error())
		}

	}
}
func report(res any) error {

	req, err := json.Marshal(res)
	if err != nil {
		return err
	}

	token := global.GVA_CLI.Publish(global.GVA_CONFIG.Mqtt.ReportTopic, 1, false, req)
	if token.Error() != nil {
		return token.Error()
	}
	return nil
}

// 过滤清洗数据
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

// http 上报分支
type HttpReport struct {
	ticker *time.Ticker
}

func NewHttpReport(des string) *HttpReport {
	return &HttpReport{ticker: time.NewTicker(time.Second)}
}

// 启动http 上报 实时状态给 sbus core
func (r *HttpReport) Report() {
	for _ = range r.ticker.C {
		err := global.GVA_API.Report(global.GVA_STORE.All())
		if err != nil {
			log.Error(err.Error())
		}
	}

}

package core

import (
	"encoding/json"
	"strconv"
	"time"
	"trcb"
	"trcb/global"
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
func filter(md []*trcb.Model) []*trcb.Model {
	for _, m := range md {
		var needPoint []trcb.Point
		for _, p := range m.Points {
			if p.Er {
				needPoint = append(needPoint, p)
			}
		}
		m.Points = needPoint
	}
	
	return md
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

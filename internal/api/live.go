package api

import (
	"sort"

	"trcb/global"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// LiveApi 提供运行时只读视图。
//
// 数据直接来自内存状态存储（采集循环每轮写入），**不触发任何采集**，
// 因此可以放心地被前端高频轮询。
type LiveApi struct{}

// LivePoint 一个点位的当前值。
//
// 不含 Rate/Interval 等配置项：看板关心的是"现在是多少"，
// 配置请走 /api/v1/models。
type LivePoint struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Des      string  `json:"des"`
	Symbol   string  `json:"symbol"`
	Address  string  `json:"address"`
	Value    float64 `json:"value"`
	StrValue string  `json:"strValue"`
	Code     uint    `json:"code"`
	Er       bool    `json:"er"`
	Type     uint    `json:"type"`
}

// LiveModel 一个模型的当前快照。
type LiveModel struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Status int32       `json:"status"`
	Points []LivePoint `json:"points"`
}

// Snapshot 全部模型的当前值。
//
// 只包含"已经采到过数据"的模型：从未采集成功的模型不会出现在这里，
// 前端据此可以区分"没配置"和"配置了但还没采到"。
func (a *LiveApi) Snapshot(ctx *gin.Context) {
	store := global.GVA_STORE
	if store == nil {
		response.FailWithMessage("状态存储未初始化", ctx)
		return
	}

	models := store.All()
	out := make([]LiveModel, 0, len(models))

	for _, m := range models {
		lm := LiveModel{
			ID:     m.ID,
			Name:   m.Name,
			Status: m.Status,
			Points: make([]LivePoint, 0, len(m.Points)),
		}
		for _, p := range m.Points {
			lm.Points = append(lm.Points, LivePoint{
				ID:       p.ID,
				Name:     p.Name,
				Des:      p.Des,
				Symbol:   p.Symbol,
				Address:  p.Address,
				Value:    p.Value,
				StrValue: p.StrValue,
				Code:     p.Code,
				Er:       p.Er,
				Type:     uint(p.Type),
			})
		}
		out = append(out, lm)
	}

	// 存储是 map，遍历无序；固定按 ID 排序，前端表格才不会跳
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })

	response.OkWithData(out, ctx)
}

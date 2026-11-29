package api

import (
	"trcb/global"
	"trcb/internal/bus"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// PointApi 流程编排用的点位选项。
type PointApi struct{}

// pointOptionPoint 一个可选点位。
type pointOptionPoint struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Des  string `json:"des"`
	// Act > 0 表示可写
	Act uint8 `json:"act"`
}

// pointOptionModel 一个可选模型。
type pointOptionModel struct {
	ID     string             `json:"id"`
	Name   string             `json:"name"`
	Node   string             `json:"node"`
	Local  bool               `json:"local"`
	Points []pointOptionPoint `json:"points"`
}

// Options 返回编排编辑器可选的模型与点位。
//
// 只取本机配置是不够的：从机的模型在本机配置库里不存在（它们由从机自己
// 采集、经总线汇总上来），但实时库里已经有这些点位的当前值，读点位是能
// 用的。所以这里把两边合并：
//
//	本机配置库  提供完整模型与点位（即使还没采集到数据）
//	实时库      补充从机模型（已汇总到本机）
//	总线成员表  给从机模型标注归属节点，写入时需要据此路由
func (a *PointApi) Options(ctx *gin.Context) {
	items := make([]pointOptionModel, 0, 8)
	seen := make(map[string]bool)

	// 1) 本机配置
	if global.GVA_CFGSTORE != nil {
		models, err := global.GVA_CFGSTORE.Models()
		if err == nil {
			for _, m := range models {
				pm := pointOptionModel{ID: m.ID, Name: m.Name, Local: true, Points: []pointOptionPoint{}}
				for _, p := range m.Points {
					pm.Points = append(pm.Points, pointOptionPoint{
						ID: p.ID, Name: p.Name, Des: p.Des, Act: uint8(p.Act),
					})
				}
				items = append(items, pm)
				seen[m.ID] = true
			}
		}
	}

	// 2) 归属节点：从机模型 -> 节点
	owner := make(map[string]string)
	if h, ok := global.GetBus().(*bus.Hub); ok && h != nil {
		for _, p := range h.Peers() {
			for _, inv := range p.Inventory {
				owner[inv.ModelID] = string(p.ID)
			}
		}
	}

	// 3) 实时库补充远端模型
	if global.GVA_STORE != nil {
		for _, m := range global.GVA_STORE.All() {
			if seen[m.ID] {
				// 本地模型：用实时值补 name（配置里可能为空）
				for i := range items {
					if items[i].ID == m.ID && items[i].Name == "" {
						items[i].Name = m.Name
					}
				}
				continue
			}
			pm := pointOptionModel{
				ID:     m.ID,
				Name:   m.Name,
				Node:   owner[m.ID],
				Local:  false,
				Points: []pointOptionPoint{},
			}
			for _, p := range m.Points {
				pm.Points = append(pm.Points, pointOptionPoint{
					ID: p.ID, Name: p.Name, Des: p.Des, Act: uint8(p.Act),
				})
			}
			items = append(items, pm)
			seen[m.ID] = true
		}
	}

	response.OkWithData(gin.H{"items": items}, ctx)
}

package api

import (
	"trcb/global"
	"trcb/internal/bus"
)

// pointOptionPoint 一个可选点位。
type pointOptionPoint struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Des  string `json:"des"`
	// Act > 0 表示可写
	Act uint8 `json:"act"`
}

// pointOptionModel 一个可选模型。
//
// Source 标明来源，这是重点：从机模型不进本机配置库，只在实时库里，
// 任何"按模型下拉"的地方都必须用它判断能不能选、写入时要路由到哪。
// 之前每加一个界面就漏一次（编排点位、全量上报模型），
// 统一到这里之后，新界面用 mergedModels 就不会再踩。
type pointOptionModel struct {
	ID     string             `json:"id"`
	Name   string             `json:"name"`
	Source string             `json:"source"` // local | remote
	Node   string             `json:"node"`   // 所在节点；local 时为本机编号
	Local  bool               `json:"local"`
	Points []pointOptionPoint `json:"points"`
}

// mergedModels 合并本机配置与总线汇总的模型。
//
// includeRemote=false 时只返回本机配置库里的模型（配置编辑面用）。
//
//	本机配置库  完整模型与点位（即使还没采集到数据）
//	实时库      补充从机模型（由总线汇总到本机）
//	总线成员表  给从机模型标注归属节点
func mergedModels(includeRemote bool) []pointOptionModel {
	items := make([]pointOptionModel, 0, 8)
	seen := make(map[string]bool)

	localNode := ""
	if global.GVA_CONFIG != nil {
		localNode = global.GVA_CONFIG.Local.Number
	}

	if global.GVA_CFGSTORE != nil {
		models, err := global.GVA_CFGSTORE.Models()
		if err == nil {
			for _, m := range models {
				pm := pointOptionModel{
					ID: m.ID, Name: m.Name,
					Source: "local", Node: localNode, Local: true,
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
	}

	if !includeRemote {
		return items
	}

	// 归属节点：从机模型 -> 节点
	owner := make(map[string]string)
	if h, ok := global.GetBus().(*bus.Hub); ok && h != nil {
		for _, p := range h.Peers() {
			for _, inv := range p.Inventory {
				owner[inv.ModelID] = string(p.ID)
			}
		}
	}

	if global.GVA_STORE != nil {
		for _, m := range global.GVA_STORE.All() {
			if seen[m.ID] {
				// 本机模型：用实时值补一下配置里可能为空的名称
				for i := range items {
					if items[i].ID == m.ID && items[i].Name == "" {
						items[i].Name = m.Name
					}
				}
				continue
			}
			pm := pointOptionModel{
				ID: m.ID, Name: m.Name,
				Source: "remote", Node: owner[m.ID], Local: false,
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

	return items
}

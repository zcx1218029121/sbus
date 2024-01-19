package mb

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"trcb"
)

// modus 分组
type Group struct {
	salveId int64
	fun     int
	start   int
	Mp      []*modbusPoint
	size    int
}

// 分组标识
type Ident struct {
	slaveId byte
	fun     byte
}

func (g *Group) Add(p *modbusPoint) {
	g.Mp = append(g.Mp, p)
	g.size += p.quantitySize()
}

// 根据 slaveId  fun 进行分组
func groupsByIdent(ps []trcb.Point) map[Ident][]*modbusPoint {
	result := make(map[Ident][]*modbusPoint)
	for _, p := range ps {
		mb := newModbusPoint(p)
		if sg, ok := result[mb.getIdent()]; ok {
			sg = append(sg, mb)
			result[mb.getIdent()] = sg
		} else {
			sg = make([]*modbusPoint, 0)
			sg = append(sg, mb)
			result[mb.getIdent()] = sg
		}
	}
	// 确保分组之后的数组是有序的
	for _, v := range result {
		sort.SliceStable(v, func(i, j int) bool {
			return v[i].offset < v[j].offset
		})

	}
	return result
}

func groups(ps []trcb.Point) map[Ident][]*Group {
	sps := groupsByIdent(ps)
	result := make(map[Ident][]*Group)
	for id, v := range sps {
		group := &Group{salveId: int64(id.slaveId), fun: int(id.fun), Mp: make([]*modbusPoint, 0)}
		prev := v[0]
		result[id] = []*Group{}
		for _, mp := range v {
			// 判断寄存器是否连续
			if mp.offset != prev.offset+int64(mp.quantitySize()) {
				if len(group.Mp) != 0 {
					result[id] = append(result[id], group)
				}
				// 设置下一个请求组的点位
				group = &Group{salveId: int64(id.slaveId), start: int(mp.offset), fun: int(id.fun), Mp: make([]*modbusPoint, 0)}
			}
			group.Add(mp)
			prev = mp
		}
		// 添加最后一组
		result[id] = append(result[id], group)
	}
	return result
}
func (g *Group) ParsePointValue(bf *bytes.Buffer) []trcb.Point {
	points := make([]trcb.Point, 0)
	// 这里已经确保有序了 所以在这里直接按顺序解析即可
	for _, mp := range g.Mp {
		if mp.Type == trcb.Hex {
			content := make([]byte, mp.quantitySize()*2)
			binary.Read(bf, binary.BigEndian, &content)
			mp.StrValue = hex.EncodeToString(content)
		} else if mp.Type == trcb.Str {
			// 默认采用 utf-8 除非出现意外的中文情况 再考虑
			content := make([]byte, mp.quantitySize()*2)
			binary.Read(bf, binary.BigEndian, &content)
			if isByteArrayNonZero(content) {
				mp.StrValue = string(content)
				//删除空格
				mp.StrValue = strings.TrimSpace(mp.StrValue)
			} else {
				mp.StrValue = string("")
			}
		} else if mp.Type == trcb.Arry {
			var builder strings.Builder
			for i := 0; i < mp.quantitySize(); i++ {
				builder.WriteString(fmt.Sprintf("%04X", uint16(Read[uint16](bf, mp.order))))
			}
			mp.StrValue = builder.String()
		} else {
			mp.ParseValue(bf)
		}
		points = append(points, mp.Point)
	}
	return points
}

func isByteArrayNonZero(b []byte) bool {
    for _, v := range b {
        if v != 0 {
            return true 
        }
    }
    return false
}

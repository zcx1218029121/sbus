package iec104

import "trcb"

// registerProtocolMeta 声明本协议的点位地址结构与元数据键。
//
// 地址就是 104 的信息对象地址（IOA）；第二个字段可选，用来标注该点
// 属于哪类信息（遥测/遥信/电度），目前只用于阅读，不参与解析。
func registerProtocolMeta() {
	schema := trcb.AddressSchema{
		Title:     "IEC104 信息对象地址",
		Example:   "16385",
		Template:  "{ioa}",
		Separator: "!",
		Fields: []trcb.AddressField{
			{
				Key: "ioa", Label: "信息对象地址(IOA)", Type: "int", Required: true,
				Hint: "装置点表里定义的信息对象地址，如 16385",
			},
		},
	}

	trcb.RegisterProtocolMeta(trcb.ProtocolMeta{
		Name:    "iec104",
		Address: schema,
		PointMeta: []trcb.MetaField{
			{
				Key: "kind", Label: "信息类型", Type: "select",
				Options: []string{"measure", "single", "command"},
				Hint:    "measure 遥测 / single 遥信 / command 遥控；仅作配置提示，实际以装置上送的 ASDU 为准",
			},
		},
	})
}

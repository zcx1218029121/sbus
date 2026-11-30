package iec104

import "trcb"

// registerProtocolMeta 声明本协议的点位地址结构与元数据键。
//
// 地址就是 104 的信息对象地址（IOA）；第二个字段可选，用来标注该点
// 属于哪类信息（遥测/遥信/电度），目前只用于阅读，不参与解析。
func registerProtocolMeta() {
	schema := trcb.AddressSchema{
		Title:     "IEC104 信息对象地址",
		Example:   "16385!sc",
		Template:  "{ioa}",
		Separator: "!",
		Fields: []trcb.AddressField{
			{
				Key: "ioa", Label: "信息对象地址(IOA)", Type: "int", Required: true,
				Hint: "装置点表里定义的信息对象地址，如 16385",
			},
			{
				Key: "cmd", Label: "命令类型", Type: "select", Default: "sc",
				Options: commandOptions(),
				Hint:    "仅遥控点需要：sc 单命令 / dc 双命令 / rc 步调节 / se_* 设定值；遥测点留空",
			},
		},
	}

	cmds := make([]trcb.CommandMeta, 0, len(Commands))
	for _, c := range Commands {
		cmds = append(cmds, trcb.CommandMeta{
			Name: c.Name, TypeID: int(c.TypeID), Label: c.Label,
			// 入站：脚本拿到归一化后的命令体
			Input: `{action="command", type="` + c.Name + `", ioa=<int>, value=<number>}`,
			// 返回表 = 生成一次标准任务；要回帧必须显式调用 send()
			Output: "返回任务表则创建执行；要回帧调用 send(topic, {...})；返回 nil 表示不处理",
		})
	}

	trcb.RegisterProtocolMeta(trcb.ProtocolMeta{
		Name:     "iec104",
		Address:  schema,
		Commands: cmds,
		PointMeta: []trcb.MetaField{
			{
				Key: "kind", Label: "信息类型", Type: "select",
				Options: []string{"measure", "single", "command"},
				Hint:    "measure 遥测 / single 遥信 / command 遥控；仅作配置提示，实际以装置上送的 ASDU 为准",
			},
		},
	})
}

// commandOptions 命令类型下拉项。
func commandOptions() []trcb.FieldOption {
	out := make([]trcb.FieldOption, 0, len(Commands))
	for _, c := range Commands {
		out = append(out, trcb.FieldOption{Value: c.Name, Label: c.Label})
	}
	return out
}

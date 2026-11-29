package trcb

// MetaSchema 描述物模型 / 点位元数据里"已知键"的语义。
//
// 为什么需要它：Meta 是 map[string]string，但键并不是随便起的——
// 上报分组、驱动解析都在读固定键名。把它当不透明键值对编辑，
// 用户只能靠记忆手敲，拼错了也不会报错，只会静默失效。
//
// 现实例子（仓库现有 config.toml）：
//   - 15 个点位写了 "sLen"，而驱动读的键是 "len"（mb/point.go 的 const sLen = "len"），
//     这些点位因此按默认 48 字节读取；
//   - 2 个点位写成 " type"（带前导空格），groupData 读 Meta["type"]，
//     这两个点位永远归不到 battery / mainData 组。
//
// 未列出的键不算错误：驱动或平台可能用到自定义键，编辑时归入
// "未识别字段"并给出拼写提示，仍然原样透传。
type MetaSchema struct {
	Title  string      `json:"title"`
	Fields []MetaField `json:"fields"`
}

// MetaField 一个已知的元数据键。
type MetaField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Type: text | int | select
	Type string `json:"type"`
	// Options 建议取值（select 允许自由输入）
	Options []string `json:"options,omitempty"`
	Hint    string   `json:"hint,omitempty"`
}

// PointMetaSchema 点位元数据。
//
// 键的语义来自实际读取它的代码：
//   - type / device / g  -> initialize/runing.go、internal/api/read.go、internal/vm/fun.go 的 groupData
//   - len                -> mb/point.go 的 protoSize（Str/Hex/Arry 的读取长度）
func PointMetaSchema() MetaSchema {
	return MetaSchema{
		Title: "点位元数据",
		Fields: []MetaField{
			{
				Key: "type", Label: "业务分组类型", Type: "select",
				Options: []string{"battery", "mainData", "meterData", "inverter"},
				Hint:    "上报分组的第二层键。留空则该点位不会进入任何业务分组。",
			},
			{
				Key: "device", Label: "业务分组实例", Type: "text",
				Hint: "分组的最内层键，通常是仓位号或设备号，如 1、17。",
			},
			{
				Key: "g", Label: "组显示名", Type: "text",
				Hint: "上报报文中 data[].name 的取值，如「单仓数据1」。",
			},
			{
				Key: "len", Label: "读取长度(十六进制字符数)", Type: "int",
				Hint: "仅 Str / Hex / Arry 使用。驱动按 len/2 换算寄存器数；留空则按 24 个寄存器（48 字节）读取。",
			},
		},
	}
}

// ModelMetaSchema 物模型元数据。
//
// 模型元数据会被写进 LogicFrame.Meta，因此 645 的写帧参数
// （fe / pwd / op）也可以放在这里——它们属于协议细节，未列入本表，
// 编辑时归入"未识别字段"，仍然原样透传。
func ModelMetaSchema() MetaSchema {
	return MetaSchema{
		Title: "模型元数据",
		Fields: []MetaField{
			{Key: "model", Label: "设备型号", Type: "text", Hint: "如 gs330。平台侧用于识别设备类型。"},
			{Key: "name", Label: "设备名称", Type: "text", Hint: "平台侧展示名。"},
			{Key: "address", Label: "平台地址", Type: "text", Hint: "平台侧分配的采集终端地址。"},
		},
	}
}

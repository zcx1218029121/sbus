package trcb

// ProtocolMeta 协议的自描述信息，用于前端渲染配置表单。
//
// 设计取舍：
//   - 地址格式、以及"本协议会用到的元数据键"只有驱动自己清楚，
//     所以在 init 里由驱动注册，配置层不硬编码。
//   - 未声明的元数据键不参与任何逻辑，原样透传——配置层不做解释、
//     不做告警。协议需要哪个键，就自己声明哪个键。
type ProtocolMeta struct {
	Name    string        `json:"name"`
	Address AddressSchema `json:"address"`
	// PointMeta 该协议点位会用到的元数据键
	PointMeta []MetaField `json:"pointMeta,omitempty"`
	// ModelMeta 该协议物模型会用到的元数据键
	ModelMeta []MetaField `json:"modelMeta,omitempty"`
	// Commands 该协议支持的控制命令类型。
	//
	// 像 IEC104 那样"遥控分好几种报文"的协议必须声明出来：
	// 点位地址里要写命令类型，驱动才能组对报文。
	Commands []CommandMeta `json:"commands,omitempty"`
}

// AddressSchema 描述某个协议的地址构成。
type AddressSchema struct {
	Title   string `json:"title"`
	Example string `json:"example"`
	// Template 用 {key} 占位，仅用于展示，例如 "{slave}!{register}!{order}"
	Template string `json:"template"`
	// Separator 字段分隔符，默认 "!"
	Separator string         `json:"separator"`
	Fields    []AddressField `json:"fields"`
}

// AddressField 地址的一个组成部分。
type AddressField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Type: int | text | select
	Type     string `json:"type"`
	Required bool   `json:"required"`
	// Default 仅作为输入框的占位提示，不会在组合时自动填充。
	// 这样用户没动过的地方不会被悄悄改写。
	Default string        `json:"default,omitempty"`
	Hint    string        `json:"hint,omitempty"`
	Options []FieldOption `json:"options,omitempty"`
}

// FieldOption 下拉选项。
type FieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// MetaField 协议声明的一个元数据键。
// CommandMeta 一种控制命令类型。
type CommandMeta struct {
	// Name 配置里用的短名，如 sc / dc / se_nc
	Name string `json:"name"`
	// TypeID 协议类型标识（如 104 的 45/46/50）
	TypeID int `json:"typeId"`
	// Label 给人看的名字
	Label string `json:"label"`
	// Input 交给脚本的入参形状说明
	Input string `json:"input,omitempty"`
	// Output 脚本可以返回什么（任务/回帧/无）
	Output string `json:"output,omitempty"`
}

type MetaField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Type: text | int | select
	Type string `json:"type"`
	// Options 建议取值（select 允许自由输入）
	Options []string `json:"options,omitempty"`
	Hint    string   `json:"hint,omitempty"`
}

var protocolMetas = map[string]ProtocolMeta{}

// RegisterProtocolMeta 由驱动在 init 中调用。
func RegisterProtocolMeta(m ProtocolMeta) {
	if m.Name == "" {
		return
	}
	if m.Address.Separator == "" {
		m.Address.Separator = "!"
	}
	protocolMetas[m.Name] = m
}

// ProtocolMetas 返回全部已注册的协议元信息（副本）。
func ProtocolMetas() map[string]ProtocolMeta {
	out := make(map[string]ProtocolMeta, len(protocolMetas))
	for k, v := range protocolMetas {
		out[k] = v
	}
	return out
}

// ProtocolMetaOf 取单个协议的元信息。
func ProtocolMetaOf(name string) (ProtocolMeta, bool) {
	m, ok := protocolMetas[name]
	return m, ok
}

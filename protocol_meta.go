package trcb

// ProtocolMeta 协议的自描述信息，用于前端渲染"点位地址"的结构化配置表单。
//
// 设计取舍：
//   - 地址格式只有驱动自己最清楚（modbus 的 从站!寄存器!字节序!功能码、
//     645 的 表计地址!数据项标识……），所以由驱动在 init 里注册，
//     而不是在配置层硬编码。
//   - 前端拿到 schema 后通用渲染，新增协议不需要改前端。
//   - 结构化表单只是"帮手"，原始地址输入始终保留——非标协议总有
//     表单表达不了的情况。
type ProtocolMeta struct {
	Name    string        `json:"name"`
	Address AddressSchema `json:"address"`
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

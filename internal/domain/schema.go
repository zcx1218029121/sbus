package domain

import "encoding/json"

// ProtocolSchema 是协议的自描述。
//
// 一个源，三处使用：
//   - 前端：拿 JSON Schema 渲染"复杂参数/复杂值"的编辑控件
//   - app 层：调用 Validate 前先看 Services 是否被支持
//   - Lua：给脚本作者一个可查询的能力清单
//
// 有了它，新增协议 = 新增一个协议包 + 一份 schema，core 零改动。
type ProtocolSchema struct {
	Name    string
	Version string

	// Services 该协议支持的语义服务名。
	Services []Service

	// JSON 可选的 JSON Schema：描述 Args / Payload 的结构。
	// 为空表示该协议不提供结构化描述（例如纯标量协议）。
	JSON json.RawMessage
}

// Supports 判断协议是否声明支持某个服务。
func (s ProtocolSchema) Supports(svc Service) bool {
	for _, v := range s.Services {
		if v == svc {
			return true
		}
	}
	return false
}

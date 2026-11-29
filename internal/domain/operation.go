package domain

import (
	"encoding/json"
	"time"
)

// Service 是一次操作的语义名。
//
// 用字符串而不是数字枚举，是为了让 Lua 侧、北向 JSON、前端表单
// 都能直接读写，不需要维护三份映射表。
type Service string

const (
	// 标量体（modbus / 645）
	ServiceRead  Service = "read"
	ServiceWrite Service = "write"

	// 面向对象（698.45）
	ServiceGet    Service = "GET"
	ServiceSet    Service = "SET"
	ServiceAction Service = "ACTION"
	ServiceReport Service = "REPORT"

	// 信息域（1376.1）
	ServiceQuery   Service = "QUERY"
	ServiceControl Service = "CONTROL"
)

// IsScalarService 判断该服务是否走标量快路径。
func (s Service) IsScalarService() bool {
	return s == ServiceRead || s == ServiceWrite
}

// Operation 是所有驱动形态唯一的入参面。
//
// 关键设计：Args 是 opaque JSON，由协议自己定义。
// core 不解释它，只负责路由、幂等、权限、超时、审计。
// 语义校验由 Protocol.Validate 负责。
type Operation struct {
	ModelID string
	ItemID  string
	Service Service

	// Scalar 标量写的值。Args 非空时忽略。
	Scalar float64

	// Args 复杂参数，协议自定义 JSON。
	//   SET:    {"value": {"kind":"octets","hex":"01AF"}}
	//   ACTION: {"method":1,"params":[...]}
	Args json.RawMessage

	Timeout time.Duration
}

// Result 是 Operation 的结果。
type Result struct {
	Quality Quality
	Code    string
	Scalar  float64
	Payload json.RawMessage
}

// Ok 标量成功。
func Ok(scalar float64) Result {
	return Result{Quality: QualityGood, Scalar: scalar}
}

// OkPayload 复杂值成功。
func OkPayload(payload json.RawMessage) Result {
	return Result{Quality: QualityGood, Payload: payload}
}

// Fail 失败，带质量码与原始结果码。
func Fail(q Quality, code string) Result {
	return Result{Quality: q, Code: code}
}

// Ok 是否成功。
func (r Result) Ok() bool { return r.Quality == QualityGood }

// ToReading 把结果转成取值（When 取当前时间）。
func (r Result) ToReading(modelID, itemID string) Reading {
	return ReadingFromResult(modelID, itemID, r, time.Now())
}

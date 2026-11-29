package domain

import (
	"bytes"
	"encoding/json"
	"time"
)

// Quality 是取值的质量码。它替代了原来"把错误字符串塞进 StrValue"的做法。
type Quality uint8

const (
	// QualityGood 正常
	QualityGood Quality = iota
	// QualityTimeout 超时
	QualityTimeout
	// QualityProtocolError 协议错误 / 解析失败
	QualityProtocolError
	// QualityNoPermission 权限不允许
	QualityNoPermission
	// QualityOutOfRange 越界 / 步长超限
	QualityOutOfRange
	// QualityNotSupported 协议不支持该操作
	QualityNotSupported
	// QualityDeviceOffline 设备离线
	QualityDeviceOffline
)

func (q Quality) String() string {
	switch q {
	case QualityGood:
		return "good"
	case QualityTimeout:
		return "timeout"
	case QualityProtocolError:
		return "protocol-error"
	case QualityNoPermission:
		return "no-permission"
	case QualityOutOfRange:
		return "out-of-range"
	case QualityNotSupported:
		return "not-supported"
	case QualityDeviceOffline:
		return "device-offline"
	default:
		return "unknown"
	}
}

func (q Quality) Good() bool { return q == QualityGood }

// Reading 是"读到的一个值"，是所有驱动形态唯一的产出面。
//
// 两类协议共用这一个结构：
//   - 标量（modbus / 645）：只填 Scalar，Payload 为 nil —— 零额外开销
//   - 复杂（698 / 1376）：填 Payload，结构和类型由协议 schema 定义
//
// 下游 Store / ChangeDetector / Reporter / Lua 只认识 Reading，
// 不需要知道底层是轮询还是会话。
type Reading struct {
	ModelID string
	ItemID  string
	At      time.Time
	Quality Quality

	// Code 协议层的原始结果码：698 的 DAR、1376 的否认原因、modbus 异常码。
	// 空表示协议未返回错误码。它是给人看的，不参与比较语义之外的逻辑。
	Code string

	// Scalar 标量快路径。
	Scalar float64

	// Payload 复杂值的规范化 JSON。nil 表示这是一个标量取值。
	Payload json.RawMessage
}

// IsScalar 是否为标量取值。
func (r Reading) IsScalar() bool { return len(r.Payload) == 0 }

// Equal 判断两次取值在"业务语义上"是否相同。
//
// 刻意不比较 At：时间戳不是业务值，变化检测不应因此触发。
// 复杂值用规范化 JSON 比较，保证 {"a":1,"b":2} 与 {"b":2,"a":1} 视为相同。
func (r Reading) Equal(o Reading) bool {
	if r.Quality != o.Quality || r.Code != o.Code {
		return false
	}
	if r.IsScalar() != o.IsScalar() {
		return false
	}
	if r.IsScalar() {
		return r.Scalar == o.Scalar
	}
	return bytes.Equal(CanonicalJSON(r.Payload), CanonicalJSON(o.Payload))
}

// CanonicalJSON 把 JSON 规范化：键排序、去除无意义的空白。
//
// 依赖 encoding/json 对 map 键排序的稳定行为，因此 round-trip 一次即可。
// 解析失败时原样返回（宁可误报变化，也不要静默吞掉数据）。
func CanonicalJSON(raw json.RawMessage) []byte {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return b
}

// ReadingFromResult 把驱动的 Result 转成 Reading。
// 这是"两条入口归一化"发生的地方之一。
func ReadingFromResult(modelID, itemID string, res Result, at time.Time) Reading {
	return Reading{
		ModelID: modelID,
		ItemID:  itemID,
		At:      at,
		Quality: res.Quality,
		Code:    res.Code,
		Scalar:  res.Scalar,
		Payload: res.Payload,
	}
}

// ReadingFromError 为驱动返回的 Go error 构造一条带质量码的取值。
// 让"失败"也是一种 Reading，而不是丢弃 —— 否则上层无法区分
// "没采到" 和 "采到了但网络断了"。
func ReadingFromError(modelID, itemID string, q Quality, err error, at time.Time) Reading {
	code := ""
	if err != nil {
		code = err.Error()
	}
	return Reading{ModelID: modelID, ItemID: itemID, At: at, Quality: q, Code: code}
}

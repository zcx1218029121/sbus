package domain

import (
	"encoding/json"
	"time"
)

// Kind 北向信封的语义类别。
type Kind uint8

const (
	// KindTelemetry 采集数据上送
	KindTelemetry Kind = iota
	// KindCommand 北向下发的指令
	KindCommand
	// KindAck 执行回执
	KindAck
	// KindLog 日志 / 诊断
	KindLog
)

func (k Kind) String() string {
	switch k {
	case KindTelemetry:
		return "telemetry"
	case KindCommand:
		return "command"
	case KindAck:
		return "ack"
	case KindLog:
		return "log"
	default:
		return "unknown"
	}
}

// Envelope 是 app 层与北向连接层之间唯一的交汇点。
//
// 边界约定：
//   - app 层知道"发什么"，把内容装进 Envelope，但不知道走 MQTT 还是 HTTP
//   - 北向连接层知道"怎么送到"，负责重连、离线缓冲、幂等、背压，
//     但不知道 Payload 里是采集值还是工单回执
//
// Topic 是语义主题，不是物理主题；物理主题由连接层的 gateway 映射。
type Envelope struct {
	Kind    Kind
	Topic   string
	Key     string
	At      time.Time
	Payload json.RawMessage
	Meta    map[string]string
}

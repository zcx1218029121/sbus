package port

import (
	"context"

	"trcb/internal/domain"
)

// Reporter 是 app 层眼里"往外发"的全部能力。
//
// app 层调用它，不知道底层是 MQTT 还是 HTTP 回调。
type Reporter interface {
	Report(ctx context.Context, batch ReportBatch) error
}

// ReportBatch 一次上送的内容。
//
// 刻意保留 []domain.Reading：标量与复杂值在这里天然混在一起，
// 由 Reporter 的实现决定怎么编码（标量就用旧格式，复杂值塞结构化字段）。
type ReportBatch struct {
	// DeviceID 设备/柜编号。
	DeviceID string
	// Readings 本次需要上送的取值（已经过变化检测）。
	Readings []domain.Reading
}

// CommandSource 是北向指令的入向。
type CommandSource interface {
	// Commands 返回指令流。返回的 channel 关闭表示入向不可用。
	Commands(ctx context.Context) (<-chan domain.Envelope, error)
}

// LinkState 传输层连接状态。会话层（Gateway）用它驱动重连与离线缓冲。
type LinkState uint8

const (
	LinkConnecting LinkState = iota
	LinkOnline
	LinkBackoff
	LinkClosed
)

func (s LinkState) String() string {
	switch s {
	case LinkConnecting:
		return "connecting"
	case LinkOnline:
		return "online"
	case LinkBackoff:
		return "backoff"
	case LinkClosed:
		return "closed"
	default:
		return "unknown"
	}
}

// Link 是最薄的一层传输端口：只管把信封送出去 / 收进来。
//
// 它不知道"要不要重发"、"断线了怎么缓冲" —— 那是 Gateway 的事。
type Link interface {
	Name() string
	State() LinkState
	Send(ctx context.Context, env domain.Envelope) error
	Recv() <-chan domain.Envelope
	Close(ctx context.Context) error
}

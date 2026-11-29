// Package port 定义领域与外部世界之间的接口。
//
// 依赖方向：adapter -> app -> port -> domain
// port 只依赖 domain，不依赖任何具体实现。
package port

import (
	"context"

	"trcb/internal/domain"
)

// Conn 是两种驱动形态共享的帧收发面。
//
// 这是你原有 trcb.Client 已经做对的部分：拨号、读写、拆包都在下面，
// 不需要因为 698/1376 而改动。
type Conn interface {
	Send(ctx context.Context, frame []byte) error
	Recv(ctx context.Context) ([]byte, error)
	Close(ctx context.Context) error
}

// Poller 是"轮询型"驱动：modbus、645。
//
// 一次交互 = 一批扁平标量读/写。
type Poller interface {
	// Poll 读取一批数据项。
	Poll(ctx context.Context, items []domain.ItemRef) ([]domain.Reading, error)
	// Apply 下发一批操作。
	Apply(ctx context.Context, ops []domain.Operation) ([]domain.Result, error)
}

// Protocol 是"会话型"驱动：698.45、1376.1。
//
// 一次交互 = 在一条已建立的会话上执行一个服务，
// 外加可能随时到达的主动上报。
type Protocol interface {
	// Open 建立应用层会话（698 的 CONNECT、1376 的 AFN=0x01 初始化）。
	Open(ctx context.Context) error

	// Invoke 在会话上执行一个服务。
	Invoke(ctx context.Context, op domain.Operation) (domain.Result, error)

	// Reports 主动上报通道（698 REPORT、1376 AFN=0x06）。
	Reports() <-chan domain.Reading

	// Close 释放会话。
	Close(ctx context.Context) error

	// Describe 协议自描述，供前端渲染与能力判断。
	Describe() domain.ProtocolSchema

	// Validate 协议级语义校验：该 OAD 支不支持 GET、该属性可不可写、参数类型对不对。
	// app 层无法做这类校验，因为它不懂协议语义。
	Validate(op domain.Operation) error
}

// ReadingSource 把"轮询型"和"会话型"统一成同一个产出面。
//
// 这是整个归一化的接缝：下游 Pipeline / Store / ChangeDetector / Reporter
// 只依赖这一个接口，完全不关心底层驱动是哪种形态。
type ReadingSource interface {
	// SourceID 源标识，用于日志与隔离。
	SourceID() string
	// Collect 拉取/排空一轮数据。返回的 Reading 里失败也要有一条带质量码的记录，
	// 不要把错误变成"没有数据"。
	Collect(ctx context.Context) ([]domain.Reading, error)
	// Close 释放资源。
	Close(ctx context.Context) error
}

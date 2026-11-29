// Package app 是应用层：负责任务编排，不承载业务规则。
//
// 业务序列是数据（Lua 脚本 + 步骤定义），app 层是运行这些数据的解释器与管道。
// app 层不允许出现具体业务点位名（如 openTheDoor / batteryInPlace），
// 一旦出现就说明业务泄漏回了 Go 代码。
package app

import (
	"context"
	"time"

	"trcb/internal/domain"
	"trcb/internal/port"
)

// PollingSource 把轮询型驱动（modbus / 645）适配成 ReadingSource。
//
// 它只是"定时调一次 Poll"，没有其他逻辑 —— 这正是归一化该有的样子。
type PollingSource struct {
	ID     string
	Poller port.Poller
	Items  []domain.ItemRef
}

func NewPollingSource(id string, p port.Poller, items []domain.ItemRef) *PollingSource {
	return &PollingSource{ID: id, Poller: p, Items: items}
}

func (s *PollingSource) SourceID() string { return s.ID }

func (s *PollingSource) Collect(ctx context.Context) ([]domain.Reading, error) {
	if s.Poller == nil {
		return nil, nil
	}
	return s.Poller.Poll(ctx, s.Items)
}

func (s *PollingSource) Close(ctx context.Context) error { return nil }

// SessionSource 把会话型驱动（698 / 1376）适配成 ReadingSource。
//
// 产出有两个来源，但都归一成 []domain.Reading：
//  1. 主动上报：非阻塞排空 Protocol.Reports()
//  2. 主动拉取：对配置里列出的数据项逐个 Invoke(GET/QUERY)
//
// 失败也产出一条带质量码的 Reading，而不是丢弃 ——
// 否则上层无法区分"没采到"和"采到了但协议报错"。
type SessionSource struct {
	ID    string
	Proto port.Protocol
	// Items 需要主动拉取的数据项。为空表示该协议纯靠主动上报。
	Items []domain.ItemRef
	// OpTimeout 单次 Invoke 超时，<=0 时用 5s。
	OpTimeout time.Duration
}

func NewSessionSource(id string, p port.Protocol, items []domain.ItemRef) *SessionSource {
	return &SessionSource{ID: id, Proto: p, Items: items}
}

func (s *SessionSource) SourceID() string { return s.ID }

func (s *SessionSource) Collect(ctx context.Context) ([]domain.Reading, error) {
	if s.Proto == nil {
		return nil, nil
	}

	out := make([]domain.Reading, 0, len(s.Items))

	// 1. 先排空主动上报，非阻塞
	if ch := s.Proto.Reports(); ch != nil {
	drain:
		for {
			select {
			case r, ok := <-ch:
				if !ok {
					break drain
				}
				out = append(out, r)
			default:
				break drain
			}
		}
	}

	// 2. 再按需主动拉取
	timeout := s.OpTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	for _, it := range s.Items {
		idx := it
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		default:
		}

		opCtx, cancel := context.WithTimeout(ctx, timeout)
		svc := domain.ServiceGet
		if idx.Kind == domain.KindInfoDomain {
			svc = domain.ServiceQuery
		}
		res, err := s.Proto.Invoke(opCtx, domain.Operation{
			ModelID: idx.ModelID,
			ItemID:  idx.ItemID,
			Service: svc,
			Timeout: timeout,
		})
		cancel()

		if err != nil {
			out = append(out, domain.ReadingFromError(
				idx.ModelID, idx.ItemID, domain.QualityProtocolError, err, time.Now()))
			continue
		}
		out = append(out, res.ToReading(idx.ModelID, idx.ItemID))
	}

	return out, nil
}

func (s *SessionSource) Close(ctx context.Context) error {
	if s.Proto == nil {
		return nil
	}
	return s.Proto.Close(ctx)
}

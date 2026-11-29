package app

import (
	"context"

	"trcb/internal/domain"
	"trcb/internal/port"
)

// Pipeline 是采集到上送的主管道。
//
// 它不认识任何协议：只对一组 ReadingSource 调用 Collect，
// 把结果写进 Store，经 ChangeDetector 过滤后交 Reporter。
//
//	Poller   ──┐
//	           ├──> []Reading ──> Store ──> Detector ──> Reporter
//	Protocol ──┘
//
// 这条管道跑通，就证明"归一化"成立：标量协议和会话协议
// 在下游完全是同一种东西。
type Pipeline struct {
	Sources  []port.ReadingSource
	Store    port.ReadingStore
	Detector *ChangeDetector
	Reporter port.Reporter
	DeviceID string
}

func NewPipeline(deviceID string, store port.ReadingStore, reporter port.Reporter) *Pipeline {
	return &Pipeline{
		Store:    store,
		Detector: NewChangeDetector(),
		Reporter: reporter,
		DeviceID: deviceID,
	}
}

// AddSource 注册一个数据源。
func (p *Pipeline) AddSource(s port.ReadingSource) {
	if s != nil {
		p.Sources = append(p.Sources, s)
	}
}

// CollectOnce 跑一轮：取数 -> 入库 -> 变化检测 -> 上送。
//
// 单源失败不影响其他源（边缘场景下串口 A 坏了不能让串口 B 也停）。
func (p *Pipeline) CollectOnce(ctx context.Context) (port.ReportBatch, error) {
	batch := port.ReportBatch{DeviceID: p.DeviceID}

	for _, s := range p.Sources {
		readings, err := s.Collect(ctx)
		if err != nil {
			// 记录但继续：一个源挂了不能拖垮整条管道
			continue
		}
		for _, r := range readings {
			if p.Store != nil {
				p.Store.Put(r)
			}
		}
		batch.Readings = append(batch.Readings, p.Detector.Diff(readings)...)
	}

	if len(batch.Readings) == 0 || p.Reporter == nil {
		return batch, nil
	}
	if err := p.Reporter.Report(ctx, batch); err != nil {
		return batch, err
	}
	return batch, nil
}

// Snapshot 返回某个模型当前取值。
func (p *Pipeline) Snapshot(modelID string) []domain.Reading {
	if p.Store == nil {
		return nil
	}
	return p.Store.Snapshot(modelID)
}

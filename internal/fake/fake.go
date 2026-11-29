// Package fake 提供驱动与端口的测试替身。
//
// 它的存在本身就是架构改善的证据：改造前测一个采集流程需要真串口、
// 真 MQTT、真 SQLite；改造后只需要这几个假实现。
package fake

import (
	"context"
	"encoding/json"
	"sync"

	"trcb/internal/domain"
	"trcb/internal/port"
)

// ---- 轮询型驱动 ----

var _ port.Poller = (*Poller)(nil)

type Poller struct {
	mu        sync.Mutex
	values    map[string]float64
	pollCalls int
	err       error
}

func NewPoller() *Poller {
	return &Poller{values: make(map[string]float64)}
}

func (p *Poller) Set(itemID string, v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.values[itemID] = v
}

func (p *Poller) SetError(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.err = err
}

func (p *Poller) PollCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pollCalls
}

func (p *Poller) Poll(ctx context.Context, items []domain.ItemRef) ([]domain.Reading, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.pollCalls++
	if p.err != nil {
		return nil, p.err
	}

	out := make([]domain.Reading, 0, len(items))
	for _, it := range items {
		out = append(out, domain.Reading{
			ModelID: it.ModelID,
			ItemID:  it.ItemID,
			Quality: domain.QualityGood,
			Scalar:  p.values[it.ItemID],
		})
	}
	return out, nil
}

func (p *Poller) Apply(ctx context.Context, ops []domain.Operation) ([]domain.Result, error) {
	out := make([]domain.Result, 0, len(ops))
	for _, op := range ops {
		out = append(out, domain.Ok(op.Scalar))
	}
	return out, nil
}

// ---- 会话型协议 ----

var _ port.Protocol = (*Protocol)(nil)

type Protocol struct {
	mu         sync.Mutex
	objects    map[string]json.RawMessage
	reports    chan domain.Reading
	openCalled bool
	closed     bool
}

func NewProtocol(reportBuffer int) *Protocol {
	return &Protocol{
		objects: make(map[string]json.RawMessage),
		reports: make(chan domain.Reading, reportBuffer),
	}
}

func (p *Protocol) SetObject(itemID string, payload json.RawMessage) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.objects[itemID] = payload
}

// EmitReport 模拟协议主动上报。
func (p *Protocol) EmitReport(r domain.Reading) {
	p.reports <- r
}

func (p *Protocol) OpenCalled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.openCalled
}

func (p *Protocol) Open(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.openCalled = true
	return nil
}

func (p *Protocol) Invoke(ctx context.Context, op domain.Operation) (domain.Result, error) {
	p.mu.Lock()
	payload, ok := p.objects[op.ItemID]
	p.mu.Unlock()

	if !ok {
		return domain.Fail(domain.QualityNotSupported, "unknown item: "+op.ItemID), nil
	}
	return domain.OkPayload(payload), nil
}

func (p *Protocol) Reports() <-chan domain.Reading { return p.reports }

func (p *Protocol) Close(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	return nil
}

func (p *Protocol) Describe() domain.ProtocolSchema {
	return domain.ProtocolSchema{
		Name:     "fake-698",
		Version:  "0.0.1",
		Services: []domain.Service{domain.ServiceGet, domain.ServiceSet, domain.ServiceAction},
		JSON:     json.RawMessage(`{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"fake 698 object"}`),
	}
}

func (p *Protocol) Validate(op domain.Operation) error {
	if !p.Describe().Supports(op.Service) {
		return errUnsupportedService(op.Service)
	}
	return nil
}

type unsupportedService string

func (u unsupportedService) Error() string { return "unsupported service: " + string(u) }

func errUnsupportedService(s domain.Service) error { return unsupportedService(s) }

// ---- 存储 ----

var _ port.ReadingStore = (*Store)(nil)

type Store struct {
	mu sync.Mutex
	m  map[string]domain.Reading
}

func NewStore() *Store { return &Store{m: make(map[string]domain.Reading)} }

func (s *Store) Put(r domain.Reading) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[r.ModelID+"|"+r.ItemID] = r
}

func (s *Store) Get(modelID, itemID string) (domain.Reading, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.m[modelID+"|"+itemID]
	return r, ok
}

func (s *Store) Snapshot(modelID string) []domain.Reading {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Reading
	for _, r := range s.m {
		if r.ModelID == modelID {
			out = append(out, r)
		}
	}
	return out
}

func (s *Store) All() []domain.Reading {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Reading, 0, len(s.m))
	for _, r := range s.m {
		out = append(out, r)
	}
	return out
}

func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

// ---- 北向上报 ----

var _ port.Reporter = (*Reporter)(nil)

type Reporter struct {
	mu      sync.Mutex
	batches []port.ReportBatch
	err     error
}

func NewReporter() *Reporter { return &Reporter{} }

func (r *Reporter) SetError(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = err
}

func (r *Reporter) Report(ctx context.Context, batch port.ReportBatch) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.batches = append(r.batches, batch)
	return nil
}

func (r *Reporter) Batches() []port.ReportBatch {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]port.ReportBatch, len(r.batches))
	copy(out, r.batches)
	return out
}

func (r *Reporter) TotalReadings() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, b := range r.batches {
		n += len(b.Readings)
	}
	return n
}

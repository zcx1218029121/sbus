package uplink

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"trcb"
)

// ---- 夹具 ----

type memSource struct {
	mu     sync.Mutex
	models map[string]*trcb.Model
	order  []string
}

func newMemSource(ms ...*trcb.Model) *memSource {
	s := &memSource{models: map[string]*trcb.Model{}}
	for _, m := range ms {
		s.Set(m)
	}
	return s
}

func (s *memSource) Set(m *trcb.Model) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.models[m.ID]; !ok {
		s.order = append(s.order, m.ID)
	}
	s.models[m.ID] = m
}

func (s *memSource) Get(id string) (*trcb.Model, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.models[id]
	return m, ok
}

func (s *memSource) All() []*trcb.Model {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*trcb.Model, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.models[id])
	}
	return out
}

type recSink struct {
	mu   sync.Mutex
	sent []Out
}

func (s *recSink) Name() string { return "test" }

func (s *recSink) Send(_ context.Context, topic string, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, Out{Topic: topic, Payload: append([]byte(nil), payload...)})
	return nil
}

func (s *recSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}

func (s *recSink) last() Out {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sent) == 0 {
		return Out{}
	}
	return s.sent[len(s.sent)-1]
}

func mkModel(id string, points ...trcb.Point) *trcb.Model {
	return &trcb.Model{ID: id, Name: id, Points: points}
}

func point(id, name, des, g, dev string, v float64) trcb.Point {
	return trcb.Point{
		ID: id, Name: name, Des: des, Value: v, Er: true,
		Meta: map[string]string{"type": "t", "device": dev, "g": g},
	}
}

func newPipe(src Source, sink Sink, s Settings) *Pipeline {
	return New(Options{
		Settings: NewHolder(s),
		Router:   SingleRouter{Sink: sink},
		Source:   src,
		Gid:      "G1",
	})
}

// ---- 组装 ----

// TestAssembleBuiltinGroupsByMeta 内置格式按 meta 分组，只发 Er 点位。
func TestAssembleBuiltinGroupsByMeta(t *testing.T) {
	src := newMemSource(mkModel("m1",
		point("v", "电压", "电池电压", "单仓1", "1", 100),
		trcb.Point{ID: "skip", Name: "不参与", Er: false},
	))
	sink := &recSink{}
	p := newPipe(src, sink, Settings{FullModels: []string{"m1"}})

	msgs, err := p.assemble(src.All())
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("应产出 1 条，实际 %d", len(msgs))
	}

	var rep struct {
		Gid  string `json:"gid"`
		Data []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Points []struct {
				Name string  `json:"name"`
				Val  float64 `json:"val"`
			} `json:"points"`
		} `json:"data"`
	}
	if err := json.Unmarshal(msgs[0].Payload, &rep); err != nil {
		t.Fatalf("报文不是 JSON: %v", err)
	}
	if rep.Gid != "G1" {
		t.Fatalf("gid = %q", rep.Gid)
	}
	if len(rep.Data) != 1 || rep.Data[0].ID != "1" || rep.Data[0].Name != "单仓1" {
		t.Fatalf("分组不对: %+v", rep.Data)
	}
	if len(rep.Data[0].Points) != 1 {
		t.Fatalf("Er=false 的点位不该出现在报文里: %+v", rep.Data[0].Points)
	}
}

// TestAssembleWithScriptSeesRawData 组装脚本拿到的是真实点位 ID，不是序号。
func TestAssembleWithScriptSeesRawData(t *testing.T) {
	src := newMemSource(mkModel("m1", point("voltage", "电压", "电池电压", "单仓1", "1", 220)))
	sink := &recSink{}
	p := newPipe(src, sink, Settings{
		FullModels: []string{"m1"},
		Script: `
local m = models[1]
local pt = m.points[1]
return { topic = "platform/x", data = { code = pt.id, v = pt.value, grp = pt.meta.g } }`,
	})

	msgs, err := p.assemble(src.All())
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Topic != "platform/x" {
		t.Fatalf("应产出带主题的一条: %+v", msgs)
	}

	var got map[string]any
	_ = json.Unmarshal(msgs[0].Payload, &got)
	if got["code"] != "voltage" {
		t.Fatalf("code = %v，期望真实点位 ID", got["code"])
	}
	if got["grp"] != "单仓1" {
		t.Fatalf("meta 未透传: %v", got["grp"])
	}
}

// ---- 路由 ----

// TestSendRoutesToSink 组装结果要经 Router 投递到通道。
func TestSendRoutesToSink(t *testing.T) {
	src := newMemSource(mkModel("m1", point("v", "电压", "", "g", "1", 1)))
	sink := &recSink{}
	p := newPipe(src, sink, Settings{FullModels: []string{"m1"}})

	if err := p.send(context.Background(), src.All()); err != nil {
		t.Fatalf("投递失败: %v", err)
	}
	if sink.count() != 1 {
		t.Fatalf("通道应收到 1 条，实际 %d", sink.count())
	}
}

// TestRouteWithoutSink 没有通道时不静默假装成功。
func TestRouteWithoutSink(t *testing.T) {
	p := newPipe(newMemSource(), nil, Settings{})
	list := p.route(context.Background(), Out{Payload: []byte("{}")})
	if len(list) != 0 {
		t.Fatalf("没有通道时应返回空，实际 %d", len(list))
	}
}

// ---- 变化上报的范围 ----

// TestCollectChangesSkipsFullModels 已走全量的模型不参与变化上报，避免重复。
func TestCollectChangesSkipsFullModels(t *testing.T) {
	src := newMemSource(
		mkModel("full", point("a", "A", "", "g", "1", 1)),
		mkModel("chg", point("b", "B", "", "g", "1", 2)),
	)
	p := newPipe(src, &recSink{}, Settings{FullModels: []string{"full"}})

	got := p.collectChanges(Settings{FullModels: []string{"full"}})
	if len(got) != 1 || got[0].ID != "chg" {
		t.Fatalf("应只剩变化上报的模型: %+v", ids(got))
	}
}

// TestCollectChangesUsesBarrier 过滤钩子要生效（去抖、抑制）。
func TestCollectChangesUsesBarrier(t *testing.T) {
	src := newMemSource(mkModel("a", point("p", "P", "", "g", "1", 1)))
	p := New(Options{
		Settings: NewHolder(Settings{}),
		Router:   SingleRouter{Sink: &recSink{}},
		Source:   src,
		Barrier:  func([]*trcb.Model) []*trcb.Model { return nil },
	})

	if got := p.collectChanges(Settings{}); len(got) != 0 {
		t.Fatalf("过滤钩子返回空时不应有模型: %+v", ids(got))
	}
}

// TestRunStopsOnCancel 退出时两个循环都要能停下来。
func TestRunStopsOnCancel(t *testing.T) {
	src := newMemSource(mkModel("m", point("p", "P", "", "g", "1", 1)))
	p := newPipe(src, &recSink{}, Settings{FullIntervalSec: 1, ChangeIntervalSec: 1})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); p.RunFull(ctx) }()
		go func() { defer wg.Done(); p.RunChange(ctx) }()
		wg.Wait()
		close(done)
	}()

	time.Sleep(150 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("取消后循环未退出")
	}
}

func ids(ms []*trcb.Model) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

// ---- 上报报文组装 ----

type testPoint struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Value    float64           `json:"value"`
	StrValue string            `json:"strValue"`
	Meta     map[string]string `json:"meta"`
}

type testModel struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Points []testPoint `json:"points"`
}

// TestAssembleReportSeesRawData 脚本能拿到真实点位 ID 与 meta。
//
// 内置报文把点位 ID 压成序号、丢掉 meta，平台字段一变就没法映射；
// 这里验证脚本路径拿到的确实原始数据。
func TestAssembleReportSeesRawData(t *testing.T) {
	models := []testModel{{
		ID:   "battery",
		Name: "电池组1",
		Points: []testPoint{
			{ID: "voltage", Name: "电压", Value: 220.5, Meta: map[string]string{"type": "battery", "g": "单仓"}},
		},
	}}

	script := `
local m = models[1]
local p = m.points[1]
return {
  topic = "platform/report",
  data = {
    dev = m.id,
    code = p.id,                          -- 真实点位 ID
    v = p.value,
    grp = p.meta and p.meta.g or "",      -- meta 可用
  },
}`

	msgs, err := Assemble(script, models, "20000001")
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("应产出 1 条，实际 %d", len(msgs))
	}
	if msgs[0].Topic != "platform/report" {
		t.Fatalf("topic = %q", msgs[0].Topic)
	}

	var got map[string]any
	if err := json.Unmarshal(msgs[0].Payload, &got); err != nil {
		t.Fatalf("产出不是 JSON: %v", err)
	}
	if got["code"] != "voltage" {
		t.Fatalf("code = %v，期望真实点位 ID", got["code"])
	}
	if got["grp"] != "单仓" {
		t.Fatalf("meta 未透传: %v", got["grp"])
	}
	if got["v"].(float64) != 220.5 {
		t.Fatalf("值 = %v", got["v"])
	}
}

// TestAssembleReportMultiple 一次可产出多条（比如按主题拆分）。
func TestAssembleReportMultiple(t *testing.T) {
	models := []testModel{{ID: "m1", Points: []testPoint{{ID: "p1", Value: 1}}}}
	script := `
return {
  { topic = "t/a", data = { v = models[1].points[1].value } },
  { topic = "t/b", data = { id = models[1].id } },
}`
	msgs, err := Assemble(script, models, "g")
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 2 || msgs[0].Topic != "t/a" || msgs[1].Topic != "t/b" {
		t.Fatalf("应产出两条不同主题: %+v", msgs)
	}
}

// TestAssembleReportNilSkips 返回 nil 表示这轮不发。
func TestAssembleReportNilSkips(t *testing.T) {
	msgs, err := Assemble(`return nil`, []testModel{}, "g")
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("应不产出，实际 %d", len(msgs))
	}
}

// TestAssembleReportNoTopic 不返回 topic 时由调用方用默认主题。
func TestAssembleReportNoTopic(t *testing.T) {
	msgs, err := Assemble(`return { data = { a = 1 } }`, []testModel{}, "g")
	if err != nil {
		t.Fatalf("组装失败: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Topic != "" {
		t.Fatalf("topic 应为空: %+v", msgs)
	}
}

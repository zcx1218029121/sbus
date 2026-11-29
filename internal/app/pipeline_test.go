package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"trcb/internal/app"
	"trcb/internal/domain"
	"trcb/internal/fake"
)

// 这两个数据项走"轮询型"驱动（modbus / 645 形态）。
func scalarItems() []domain.ItemRef {
	return []domain.ItemRef{
		{ModelID: "1", ItemID: "1#SOC", Kind: domain.KindScalar, Path: "1!400152!B!16"},
		{ModelID: "1", ItemID: "1#dy", Kind: domain.KindScalar, Path: "1!400157!B!16"},
	}
}

// 这个数据项走"会话型"协议（698 / 1376 形态），值是结构化 JSON。
func objectItems() []domain.ItemRef {
	return []domain.ItemRef{
		{ModelID: "3", ItemID: "0010:02", Kind: domain.KindObject, Path: "0010:02"},
	}
}

type harness struct {
	pipeline *app.Pipeline
	poller   *fake.Poller
	proto    *fake.Protocol
	store    *fake.Store
	reporter *fake.Reporter
}

// newHarness 组装一条同时挂载"轮询型"与"会话型"驱动的管道。
//
// 这个组装过程本身不需要串口、MQTT、SQLite —— 这就是改造的验收标准。
func newHarness(t *testing.T) *harness {
	t.Helper()

	h := &harness{
		poller:   fake.NewPoller(),
		proto:    fake.NewProtocol(8),
		store:    fake.NewStore(),
		reporter: fake.NewReporter(),
	}
	h.pipeline = app.NewPipeline("20000001", h.store, h.reporter)
	h.pipeline.AddSource(app.NewPollingSource("modbus-1", h.poller, scalarItems()))
	h.pipeline.AddSource(app.NewSessionSource("dlt698-3", h.proto, objectItems()))

	h.poller.Set("1#SOC", 66)
	h.poller.Set("1#dy", 5200)
	h.proto.SetObject("0010:02", json.RawMessage(`{"value":66,"unit":"%"}`))

	return h
}

// TestPipelineUnifiesScalarAndObject 验证归一化：
// 两种完全不同的驱动形态，产出的 Reading 在下游被同等对待。
func TestPipelineUnifiesScalarAndObject(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	batch, err := h.pipeline.CollectOnce(ctx)
	if err != nil {
		t.Fatalf("CollectOnce: %v", err)
	}

	// 首轮应上送全部 3 项（1 轮询源 2 项 + 1 会话源 1 项）
	if len(batch.Readings) != 3 {
		t.Fatalf("首轮上送数量 = %d, 期望 3", len(batch.Readings))
	}

	// 入库也应 3 项
	if got := h.store.Len(); got != 3 {
		t.Fatalf("store 数量 = %d, 期望 3", got)
	}

	// 标量走 Scalar 快路径，复杂值走 Payload —— 结构上共用同一个 Reading
	var scalar, object int
	for _, r := range batch.Readings {
		switch {
		case r.IsScalar():
			scalar++
		default:
			object++
		}
	}
	if scalar != 2 || object != 1 {
		t.Fatalf("标量 %d / 复杂 %d, 期望 2 / 1", scalar, object)
	}
}

// TestChangeDetection 验证策略层：值没变时不上送。
func TestChangeDetection(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	if _, err := h.pipeline.CollectOnce(ctx); err != nil {
		t.Fatalf("首轮: %v", err)
	}

	// 完全没变 -> 不应上送
	batch, err := h.pipeline.CollectOnce(ctx)
	if err != nil {
		t.Fatalf("次轮: %v", err)
	}
	if len(batch.Readings) != 0 {
		t.Fatalf("未变化却上送 %d 项", len(batch.Readings))
	}

	// 改一个标量 -> 只上送这一项
	h.poller.Set("1#SOC", 67)
	batch, err = h.pipeline.CollectOnce(ctx)
	if err != nil {
		t.Fatalf("三轮: %v", err)
	}
	if len(batch.Readings) != 1 {
		t.Fatalf("改 1 项却上送 %d 项", len(batch.Readings))
	}
	if batch.Readings[0].ItemID != "1#SOC" {
		t.Fatalf("上送的不是被改的项: %s", batch.Readings[0].ItemID)
	}
}

// TestObjectKeyOrderIsNotAChange 验证复杂值比较对 JSON 键顺序不敏感。
// 这是"整包字节比较会误报"担忧的解法。
func TestObjectKeyOrderIsNotAChange(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	if _, err := h.pipeline.CollectOnce(ctx); err != nil {
		t.Fatalf("首轮: %v", err)
	}

	// 语义完全相同，只有键顺序不同
	h.proto.SetObject("0010:02", json.RawMessage(`{"unit":"%","value":66}`))
	batch, err := h.pipeline.CollectOnce(ctx)
	if err != nil {
		t.Fatalf("次轮: %v", err)
	}
	if len(batch.Readings) != 0 {
		t.Fatalf("仅键顺序变化却上送 %d 项", len(batch.Readings))
	}

	// 真正改了值 -> 应该上送
	h.proto.SetObject("0010:02", json.RawMessage(`{"unit":"%","value":67}`))
	batch, err = h.pipeline.CollectOnce(ctx)
	if err != nil {
		t.Fatalf("三轮: %v", err)
	}
	if len(batch.Readings) != 1 {
		t.Fatalf("复杂值变化却上送 %d 项", len(batch.Readings))
	}
	if batch.Readings[0].IsScalar() {
		t.Fatal("复杂值被当成了标量")
	}
}

// TestSessionReportsAreDrained 验证会话型协议的主动上报。
func TestSessionReportsAreDrained(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	if _, err := h.pipeline.CollectOnce(ctx); err != nil {
		t.Fatalf("首轮: %v", err)
	}

	// 模拟协议主动上报一条结构化数据
	h.proto.EmitReport(domain.Reading{
		ModelID: "3",
		ItemID:  "report#001",
		Quality: domain.QualityGood,
		Payload: json.RawMessage(`{"event":"loadProfile","items":[1,2,3]}`),
		At:      time.Now(),
	})

	batch, err := h.pipeline.CollectOnce(ctx)
	if err != nil {
		t.Fatalf("次轮: %v", err)
	}
	if len(batch.Readings) != 1 {
		t.Fatalf("主动上报却上送 %d 项", len(batch.Readings))
	}
	if batch.Readings[0].ItemID != "report#001" {
		t.Fatalf("上报项 id 不对: %s", batch.Readings[0].ItemID)
	}
}

// TestFailureIsReportedOnce 验证失败也是一种取值，且不会刷屏。
func TestFailureIsReportedOnce(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	if _, err := h.pipeline.CollectOnce(ctx); err != nil {
		t.Fatalf("首轮: %v", err)
	}

	timeout := domain.ReadingFromError("1", "1#SOC", domain.QualityTimeout,
		errTimeout("i/o timeout"), time.Now())

	// 连续两轮同样的失败
	for i := 0; i < 2; i++ {
		changed := h.pipeline.Detector.Diff([]domain.Reading{timeout})
		if i == 0 && len(changed) != 1 {
			t.Fatalf("首次失败应上送 1 项, 实际 %d", len(changed))
		}
		if i == 1 && len(changed) != 0 {
			t.Fatalf("重复失败不应重复上送, 实际 %d", len(changed))
		}
	}

	// 恢复后应上送一次
	good := domain.Reading{ModelID: "1", ItemID: "1#SOC", Quality: domain.QualityGood, Scalar: 66}
	if changed := h.pipeline.Detector.Diff([]domain.Reading{good}); len(changed) != 1 {
		t.Fatalf("恢复后应上送 1 项, 实际 %d", len(changed))
	}
}

// TestSingleSourceFailureDoesNotBreakOthers 验证边缘场景：一个源挂了不能拖垮整条管道。
func TestSingleSourceFailureDoesNotBreakOthers(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	h.poller.SetError(errTimeout("serial port busy"))

	batch, err := h.pipeline.CollectOnce(ctx)
	if err != nil {
		t.Fatalf("单源失败不应让整条管道出错: %v", err)
	}
	// 轮询源失败，但会话源仍应产出
	if len(batch.Readings) != 1 {
		t.Fatalf("期望仅会话源 1 项, 实际 %d", len(batch.Readings))
	}
}

// TestProtocolCapabilities 验证协议自描述（前端渲染与能力判断的唯一来源）。
func TestProtocolCapabilities(t *testing.T) {
	p := fake.NewProtocol(1)
	s := p.Describe()

	if !s.Supports(domain.ServiceGet) {
		t.Fatal("应支持 GET")
	}
	if s.Supports(domain.ServiceReport) {
		t.Fatal("未声明 REPORT")
	}
	if len(s.JSON) == 0 {
		t.Fatal("schema 为空")
	}

	ctx := context.Background()
	if err := p.Open(ctx); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !p.OpenCalled() {
		t.Fatal("Open 未被调用")
	}
}

// ---- 测试用错误 ----

type errTimeout string

func (e errTimeout) Error() string { return string(e) }

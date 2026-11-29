package workflow_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"trcb/internal/app/workflow"
	"trcb/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

// ---- 测试替身 ----

type stepResult struct {
	ok      bool
	result  string
	stage   int
	err     error
	panicOn any
}

type fakeExec struct {
	mu       sync.Mutex
	byScript map[string]stepResult
	def      stepResult
	calls    []string
}

func newFakeExec() *fakeExec {
	return &fakeExec{
		byScript: map[string]stepResult{},
		def:      stepResult{ok: true, stage: -1},
	}
}

func (f *fakeExec) on(script string, r stepResult) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.byScript[script] = r
}

func (f *fakeExec) Exec(des, payload string, params map[string]string) (bool, string, int, error) {
	f.mu.Lock()
	f.calls = append(f.calls, payload)
	r, ok := f.byScript[payload]
	f.mu.Unlock()

	if !ok {
		r = f.def
	}
	if r.panicOn != nil {
		panic(r.panicOn)
	}
	return r.ok, r.result, r.stage, r.err
}

func (f *fakeExec) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	copy(out, f.calls)
	return out
}

type fakeChannel struct {
	ch      chan *model.MainBranch
	mu      sync.Mutex
	notices [][]byte
}

func newFakeChannel() *fakeChannel {
	return &fakeChannel{ch: make(chan *model.MainBranch, 8)}
}

func (c *fakeChannel) ReciveChan() chan *model.MainBranch { return c.ch }

func (c *fakeChannel) Notice(p []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notices = append(c.notices, p)
	return nil
}

func (c *fakeChannel) noticeCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.notices)
}

// ---- 夹具 ----

// newRun 构造一个 1-based 索引的流程（与现场下发的数据一致）。
func newRun(seq string, maxRetry uint, scripts ...string) *model.MainBranch {
	run := &model.MainBranch{Seq: seq, MaxRetry: maxRetry}
	for i, s := range scripts {
		run.Branch = append(run.Branch, &model.ForkBranch{
			Index:  uint(i + 1),
			Script: s,
		})
	}
	return run
}

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:wf_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: glogger.Default.LogMode(glogger.Silent),
	})
	if err != nil {
		t.Fatalf("打开内存库: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("取连接: %v", err)
	}
	sqlDB.SetMaxOpenConns(1) // :memory: + 连接池会导致各连接看到不同的库
	return db
}

func seed(t *testing.T, db *gorm.DB, run *model.MainBranch) {
	t.Helper()
	if err := db.Create(run).Error; err != nil {
		t.Fatalf("插入任务: %v", err)
	}
}

func reload(t *testing.T, db *gorm.DB, id uint) model.MainBranch {
	t.Helper()
	var got model.MainBranch
	if err := db.Preload("Branch").First(&got, id).Error; err != nil {
		t.Fatalf("读取任务: %v", err)
	}
	return got
}

// ---- 测试 ----

// TestStepsAdvanceSequentially 正常路径：步骤按 Index 顺序推进，最终完成。
func TestStepsAdvanceSequentially(t *testing.T) {
	db := openDB(t)
	exec := newFakeExec()
	eng := workflow.NewEngine(db, newFakeChannel(), exec, workflow.Options{})

	run := newRun("order-1", 3, "s1", "s2", "s3")
	seed(t, db, run)

	eng.RunOnce(context.Background())

	got := reload(t, db, run.ID)
	if !got.Done {
		t.Fatal("全部步骤成功后应标记完成")
	}
	if got.Code != model.Ok {
		t.Fatalf("Code = %d, 期望 Ok(%d)", got.Code, model.Ok)
	}
	if got.Stage != 3 {
		t.Fatalf("Stage = %d, 期望 3", got.Stage)
	}
	// 关键：成功路径不应消耗重试次数
	if got.Retry != 0 {
		t.Fatalf("成功路径 Retry = %d, 期望 0", got.Retry)
	}
	if calls := exec.called(); len(calls) != 3 {
		t.Fatalf("执行次数 = %d, 期望 3 (%v)", len(calls), calls)
	}
}

// TestRetryCountsPerFailureNotPerScan 覆盖缺陷 1：
// 重试计数只在实际失败时 +1，而不是每次扫描（原实现 50ms 一次）都 +1。
func TestRetryCountsPerFailureNotPerScan(t *testing.T) {
	db := openDB(t)
	exec := newFakeExec()
	exec.on("bad", stepResult{ok: false, result: "脚本返回失败", stage: -1})
	eng := workflow.NewEngine(db, newFakeChannel(), exec, workflow.Options{})

	run := newRun("order-2", 2, "bad")
	seed(t, db, run)

	// 第 1 次：真实失败 1 次
	eng.RunOnce(context.Background())
	got := reload(t, db, run.ID)
	if got.Retry != 1 {
		t.Fatalf("第 1 轮后 Retry = %d, 期望 1", got.Retry)
	}
	if got.Done {
		t.Fatal("未达上限不应结束")
	}

	// 第 2 次
	eng.RunOnce(context.Background())
	got = reload(t, db, run.ID)
	if got.Retry != 2 {
		t.Fatalf("第 2 轮后 Retry = %d, 期望 2", got.Retry)
	}
	if got.Done {
		t.Fatal("未达上限不应结束")
	}

	// 第 3 次：超过 MaxRetry(2) -> 放弃
	eng.RunOnce(context.Background())
	got = reload(t, db, run.ID)
	if got.Retry != 3 {
		t.Fatalf("第 3 轮后 Retry = %d, 期望 3", got.Retry)
	}
	if !got.Done {
		t.Fatal("超过 MaxRetry 后应结束")
	}
	if got.Code != model.Crash {
		t.Fatalf("Code = %d, 期望 Crash(%d)", got.Code, model.Crash)
	}
}

// TestPanicIsolatesOneRun 覆盖缺陷 2：
// 一个任务 panic 不能把其他在途任务一起终结。
func TestPanicIsolatesOneRun(t *testing.T) {
	db := openDB(t)
	exec := newFakeExec()
	exec.on("boom", stepResult{panicOn: "模拟脚本 panic"})
	eng := workflow.NewEngine(db, newFakeChannel(), exec, workflow.Options{})

	bad := newRun("order-bad", 0, "boom")
	good := newRun("order-good", 0, "g1", "g2")
	seed(t, db, bad)
	seed(t, db, good)

	eng.RunOnce(context.Background())

	badGot := reload(t, db, bad.ID)
	if !badGot.Done || badGot.Code != model.Crash {
		t.Fatalf("panic 任务应 Crash: done=%v code=%d", badGot.Done, badGot.Code)
	}

	goodGot := reload(t, db, good.ID)
	if !goodGot.Done {
		t.Fatal("健康任务被 panic 牵连，未完成")
	}
	if goodGot.Code != model.Ok {
		t.Fatalf("健康任务 Code = %d, 期望 Ok", goodGot.Code)
	}
	if goodGot.Stage != 2 {
		t.Fatalf("健康任务 Stage = %d, 期望 2", goodGot.Stage)
	}
	if goodGot.Retry != 0 {
		t.Fatalf("健康任务 Retry = %d, 期望 0", goodGot.Retry)
	}
}

// TestGotoJumpsStage 验证 resp.go(stage) 的跳转语义保持不变。
func TestGotoJumpsStage(t *testing.T) {
	db := openDB(t)
	exec := newFakeExec()
	exec.on("jump", stepResult{ok: true, result: `{"status":-200}`, stage: 3})
	eng := workflow.NewEngine(db, newFakeChannel(), exec, workflow.Options{})

	run := newRun("order-goto", 0, "jump", "skip-me", "s3")
	seed(t, db, run)
	id := run.ID

	// 第 1 轮：执行第 1 步并跳到 stage=3
	eng.RunOnce(context.Background())
	got := reload(t, db, id)
	if got.Stage != 3 {
		t.Fatalf("跳转后 Stage = %d, 期望 3", got.Stage)
	}
	if got.Done {
		t.Fatal("跳转后不应立即完成")
	}

	// 跳过了 "skip-me"
	for _, c := range exec.called() {
		if c == "skip-me" {
			t.Fatal("跳转未生效，被跳过的步骤被执行了")
		}
	}

	// 第 2 轮：Stage 已到末尾，标记完成
	eng.RunOnce(context.Background())
	got = reload(t, db, id)
	if !got.Done {
		t.Fatal("Stage 到末尾后应完成")
	}
}

// TestAbortCrashesImmediately 验证 resp.abort() 立即终结且不消耗重试。
func TestAbortCrashesImmediately(t *testing.T) {
	db := openDB(t)
	exec := newFakeExec()
	exec.on("abort", stepResult{ok: false, err: errors.New("abort"), stage: -1})
	eng := workflow.NewEngine(db, newFakeChannel(), exec, workflow.Options{})

	run := newRun("order-abort", 5, "abort")
	seed(t, db, run)

	eng.RunOnce(context.Background())
	got := reload(t, db, run.ID)
	if !got.Done {
		t.Fatal("abort 应立即结束")
	}
	if got.Code != model.Crash {
		t.Fatalf("Code = %d, 期望 Crash", got.Code)
	}
	if got.Retry != 0 {
		t.Fatalf("abort 不应消耗重试次数, Retry = %d", got.Retry)
	}
}

// TestEmptyScriptIsSkipped 验证空脚本步骤被跳过并记录 skip。
func TestEmptyScriptIsSkipped(t *testing.T) {
	db := openDB(t)
	eng := workflow.NewEngine(db, newFakeChannel(), newFakeExec(), workflow.Options{})

	run := newRun("order-skip", 0, "s1", "", "s3")
	seed(t, db, run)

	eng.RunOnce(context.Background())
	got := reload(t, db, run.ID)
	if !got.Done {
		t.Fatal("应完成")
	}
	var found bool
	for _, f := range got.Branch {
		if f.Index == 2 { // 空脚本的那一步
			found = true
			if f.Result != "skip" {
				t.Fatalf("空脚本步骤 result = %q, 期望 %q", f.Result, "skip")
			}
		}
	}
	if !found {
		t.Fatal("未找到 Index=2 的步骤")
	}
}

// TestActiveRunsFeedLua 验证替代 global.GVA_BACH 的在途任务快照。
func TestActiveRunsFeedLua(t *testing.T) {
	db := openDB(t)
	exec := newFakeExec()
	exec.on("slow", stepResult{ok: false, result: "失败", stage: -1})
	eng := workflow.NewEngine(db, newFakeChannel(), exec, workflow.Options{})

	run := newRun("order-active", 99, "slow")
	seed(t, db, run)

	eng.RunOnce(context.Background())

	active := eng.ActiveRuns()
	if len(active) != 1 {
		t.Fatalf("在途任务数 = %d, 期望 1", len(active))
	}
	if active[0].Seq != "order-active" {
		t.Fatalf("在途任务 seq = %q", active[0].Seq)
	}
}

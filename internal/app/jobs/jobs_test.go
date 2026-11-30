package jobs

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"trcb/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	// 每个用例一个独立内存库，避免 cache=shared 导致数据串台
	dsn := "file:" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: glogger.Default.LogMode(glogger.Silent),
	})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if err := db.AutoMigrate(&model.MainBranch{}, &model.ForkBranch{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	return db
}

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

// TestCronNext 常见 cron 表达式算出的下次时间。
func TestCronNext(t *testing.T) {
	cases := []struct {
		expr string
		from string
		want string
	}{
		{"*/5 * * * *", "2026-03-02 10:02:00", "2026-03-02 10:05:00"},
		{"0 3 * * *", "2026-03-02 10:02:00", "2026-03-03 03:00:00"},
		{"30 2 * * 1", "2026-03-02 10:02:00", "2026-03-09 02:30:00"}, // 下周一
		{"0 0 1 * *", "2026-03-02 10:02:00", "2026-04-01 00:00:00"},  // 下月 1 日
		{"15,45 * * * *", "2026-03-02 10:20:00", "2026-03-02 10:45:00"},
		{"0 8-18/2 * * *", "2026-03-02 09:00:00", "2026-03-02 10:00:00"},
	}

	for _, c := range cases {
		got, ok := NextRun("cron", 0, c.expr, at(c.from))
		if !ok {
			t.Fatalf("%q 无法计算下次时间", c.expr)
		}
		if got.Format("2006-01-02 15:04:05") != c.want {
			t.Fatalf("%q 从 %s 起下次 = %s, 期望 %s", c.expr, c.from, got.Format("2006-01-02 15:04:05"), c.want)
		}
	}
}

// TestCronRejectsInvalid 非法表达式要报错，而不是静默不执行。
func TestCronRejectsInvalid(t *testing.T) {
	for _, expr := range []string{"", "* * * *", "* * * * * *", "60 * * * *", "abc * * * *"} {
		if err := Validate("cron", 0, expr); err == nil {
			t.Fatalf("%q 应被拒绝", expr)
		}
	}
	if err := Validate("cron", 0, "*/5 * * * *"); err != nil {
		t.Fatalf("合法表达式被拒: %v", err)
	}
}

// TestIntervalValidate 间隔下限。
func TestIntervalValidate(t *testing.T) {
	if err := Validate("interval", 0, ""); err == nil {
		t.Fatal("间隔 0 应被拒绝")
	}
	if err := Validate("interval", 60, ""); err != nil {
		t.Fatalf("60 秒应通过: %v", err)
	}
}

func newJob(t *testing.T, store *Store, now time.Time, j *model.Job) {
	t.Helper()
	if err := store.Save(j, now); err != nil {
		t.Fatalf("保存任务失败: %v", err)
	}
}

// TestSchedulerLaunchesOnDue 到点自动生成一次执行。
func TestSchedulerLaunchesOnDue(t *testing.T) {
	db := openDB(t)
	store, err := NewStore(db)
	if err != nil {
		t.Fatalf("建存储失败: %v", err)
	}
	sch := NewScheduler(store, db, time.Second)

	now := at("2026-03-02 10:00:00")
	job := &model.Job{
		Name:        "hourly",
		Steps:       `[{"script":"return resp.ok()"}]`,
		Trigger:     "interval",
		IntervalSec: 3600,
		Enabled:     true,
	}
	newJob(t, store, now, job)
	if job.NextRunAt == 0 {
		t.Fatal("启用后应算出下次触发时间")
	}

	// 还没到点
	if err := sch.Tick(now); err != nil {
		t.Fatalf("Tick 失败: %v", err)
	}
	var n int64
	db.Model(&model.MainBranch{}).Count(&n)
	if n != 0 {
		t.Fatalf("未到点不应执行，实际 %d 条", n)
	}

	// 到点
	due := now.Add(time.Hour)
	if err := sch.Tick(due); err != nil {
		t.Fatalf("Tick 失败: %v", err)
	}
	db.Model(&model.MainBranch{}).Count(&n)
	if n != 1 {
		t.Fatalf("到点应生成 1 条执行，实际 %d", n)
	}

	var run model.MainBranch
	db.Preload("Branch").First(&run)
	if run.Seq[:4] != "job-" {
		t.Fatalf("执行 Seq = %q, 应以 job- 开头", run.Seq)
	}
	if len(run.Branch) != 1 {
		t.Fatalf("步骤数 = %d, 期望 1", len(run.Branch))
	}

	// 下次触发时间应已推进
	var got model.Job
	db.First(&got, job.ID)
	if got.NextRunAt != due.Add(time.Hour).Unix() {
		t.Fatalf("NextRunAt = %d, 期望 %d", got.NextRunAt, due.Add(time.Hour).Unix())
	}
}

// TestSchedulerSkipsDisabled 停用的任务不调度。
func TestSchedulerSkipsDisabled(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	sch := NewScheduler(store, db, time.Second)

	now := at("2026-03-02 10:00:00")
	newJob(t, store, now, &model.Job{
		Name: "off", Steps: `[{"script":"x"}]`, Trigger: "interval", IntervalSec: 60, Enabled: false,
	})

	if err := sch.Tick(now.Add(2 * time.Hour)); err != nil {
		t.Fatalf("Tick 失败: %v", err)
	}
	var n int64
	db.Model(&model.MainBranch{}).Count(&n)
	if n != 0 {
		t.Fatalf("停用任务不应执行，实际 %d 条", n)
	}
}

// TestTriggerNow 手动触发一次，且不改变排期。
func TestTriggerNow(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	sch := NewScheduler(store, db, time.Second)

	now := at("2026-03-02 10:00:00")
	job := &model.Job{
		Name: "manual", Steps: `[{"script":"return resp.ok()"}]`, Trigger: "cron", Cron: "0 3 * * *", Enabled: true,
	}
	newJob(t, store, now, job)

	seq, err := sch.TriggerNow(job.ID, now)
	if err != nil {
		t.Fatalf("手动触发失败: %v", err)
	}
	if seq[:4] != "job-" {
		t.Fatalf("Seq = %q", seq)
	}

	var n int64
	db.Model(&model.MainBranch{}).Count(&n)
	if n != 1 {
		t.Fatalf("手动触发应生成 1 条执行，实际 %d", n)
	}

	var got model.Job
	db.First(&got, job.ID)
	if got.NextRunAt != job.NextRunAt {
		t.Fatalf("手动触发不应改变排期: %d → %d", job.NextRunAt, got.NextRunAt)
	}
}

// TestSaveRejectsInvalidTrigger 非法触发配置必须拒绝，不能静默存下。
func TestSaveRejectsInvalidTrigger(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	now := time.Now()

	for _, j := range []*model.Job{
		{Name: "bad1", Steps: `[{"script":"x"}]`, Trigger: "cron", Cron: "nope"},
		// 间隔下限已降到 1 秒（调度器每秒扫一次），0 才是非法值
		{Name: "bad2", Steps: `[{"script":"x"}]`, Trigger: "interval", IntervalSec: 0},
		{Name: "bad3", Steps: `[{"script":"x"}]`, Trigger: "whatever"},
	} {
		if err := store.Save(j, now); err == nil {
			t.Fatalf("%s 的触发配置应被拒绝", j.Name)
		}
	}
}

// ---- 低手模式：动作模板渲染 ----

// TestRenderWrite 写入动作应生成可读且可执行的脚本。
func TestRenderWrite(t *testing.T) {
	got, err := Render("write", map[string]string{"model": "3", "point": "SOC", "value": "1"})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(got, `ctx.write("3", "SOC", 1)`) {
		t.Fatalf("生成的脚本不含预期调用:\n%s", got)
	}
	if !strings.HasSuffix(strings.TrimSpace(got), "return resp.ok()") {
		t.Fatalf("脚本应以 resp.ok() 结束（否则步骤会被判失败）:\n%s", got)
	}
}

// TestRenderUsesDefaults 未填的参数用默认值。
func TestRenderUsesDefaults(t *testing.T) {
	got, err := Render("check", map[string]string{"model": "1", "point": "V", "expect": "220"})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(got, "ctx.check(\"1\", \"V\", 220, 500, 60)") {
		t.Fatalf("默认值未生效:\n%s", got)
	}
}

// TestRenderEscapesQuotes 参数里的引号必须转义，否则生成的 Lua 语法错误。
func TestRenderEscapesQuotes(t *testing.T) {
	got, err := Render("fail", map[string]string{"msg": `他说"不行"`})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(got, `resp.fail("他说\"不行\"")`) {
		t.Fatalf("引号未转义:\n%s", got)
	}
}

// TestRenderRejectsBadNumber 数值参数非数字要报错，不能生成跑不通的脚本。
func TestRenderRejectsBadNumber(t *testing.T) {
	if _, err := Render("write", map[string]string{"model": "1", "point": "p", "value": "abc"}); err == nil {
		t.Fatal("非数字应报错")
	}
	if _, err := Render("wait", map[string]string{"ms": "1.5"}); err == nil {
		t.Fatal("整数参数带小数应报错")
	}
}

// TestRenderRejectsMissingRequired 必填缺失要报错。
func TestRenderRejectsMissingRequired(t *testing.T) {
	if _, err := Render("write", map[string]string{"model": "1", "point": "p"}); err == nil {
		t.Fatal("缺少 value 应报错")
	}
}

// TestRenderScriptActionIsFreeform 自定义脚本动作不生成内容。
func TestRenderScriptActionIsFreeform(t *testing.T) {
	for _, action := range []string{"script", ""} {
		got, err := Render(action, nil)
		if err != nil {
			t.Fatalf("%q 渲染失败: %v", action, err)
		}
		if got != "" {
			t.Fatalf("%q 不应生成脚本，实际 %q", action, got)
		}
	}
}

// TestRenderUnknownAction 未知动作要报错。
func TestRenderUnknownAction(t *testing.T) {
	if _, err := Render("nope", nil); err == nil {
		t.Fatal("未知动作应报错")
	}
}

// ---- 嵌套步骤编译 ----

func mustCompile(t *testing.T, steps []model.JobStep, name string) []model.JobStep {
	t.Helper()
	flat, err := Compile(steps, name)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return flat
}

// TestCompileLoopIndices 循环展开成 计数初始化 → 判断 → 循环体 → 自增回跳。
func TestCompileLoopIndices(t *testing.T) {
	flat := mustCompile(t, []model.JobStep{
		{
			Action: "loop",
			Args:   map[string]string{"times": "3"},
			Children: []model.JobStep{
				{Action: "wait", Args: map[string]string{"ms": "10"}},
			},
		},
	}, "demo")

	if len(flat) != 4 {
		t.Fatalf("展开后应 4 步，实际 %d", len(flat))
	}

	// step0 置零
	if !strings.Contains(flat[0].Script, `ctx.set("job:demo:loop:1", "0")`) {
		t.Fatalf("step0 应是计数器置零:\n%s", flat[0].Script)
	}
	// step1 判断：到 3 次跳到末尾 4
	if !strings.Contains(flat[1].Script, "c >= 3") || !strings.Contains(flat[1].Script, "resp.go(4)") {
		t.Fatalf("step1 判断应跳到 4:\n%s", flat[1].Script)
	}
	// step2 循环体
	if !strings.Contains(flat[2].Script, "ctx.wait(10)") {
		t.Fatalf("step2 应是循环体:\n%s", flat[2].Script)
	}
	// step3 自增并回跳到 1
	if !strings.Contains(flat[3].Script, "c + 1") || !strings.Contains(flat[3].Script, "resp.go(1)") {
		t.Fatalf("step3 应自增并回跳:\n%s", flat[3].Script)
	}
}

// TestCompileIfIndices 条件展开成 判断 → 则分支 → 跳过否则 → 否则分支。
func TestCompileIfIndices(t *testing.T) {
	flat := mustCompile(t, []model.JobStep{
		{Action: "set", Args: map[string]string{"key": "flag", "value": "a"}},
		{
			Action: "if",
			Args:   map[string]string{"key": "flag", "op": "eq", "value": "a"},
			Children: []model.JobStep{
				{Action: "set", Args: map[string]string{"key": "flag", "value": "b"}},
			},
			Else: []model.JobStep{
				{Action: "fail", Args: map[string]string{"msg": "不该走到这里"}},
			},
		},
	}, "demo")

	// 0:set 1:if判断 2:then 3:跳过 4:else
	if len(flat) != 5 {
		t.Fatalf("展开后应 5 步，实际 %d", len(flat))
	}
	if !strings.Contains(flat[1].Script, "resp.go(2)") || !strings.Contains(flat[1].Script, "resp.go(4)") {
		t.Fatalf("条件应跳 2 或 4:\n%s", flat[1].Script)
	}
	if !strings.Contains(flat[3].Script, "resp.go(5)") {
		t.Fatalf("then 末尾应跳到 5（末尾）:\n%s", flat[3].Script)
	}
}

// TestCompileNested 条件与循环可以互相嵌套。
func TestCompileNested(t *testing.T) {
	flat := mustCompile(t, []model.JobStep{
		{
			Action: "loop",
			Args:   map[string]string{"times": "2"},
			Children: []model.JobStep{
				{
					Action:   "if",
					Args:     map[string]string{"key": "k", "op": "neq", "value": "x"},
					Children: []model.JobStep{{Action: "wait", Args: map[string]string{"ms": "1"}}},
				},
			},
		},
	}, "demo")

	// 0 循环置零、1 循环判断、2 条件判断、3 则分支、4 跳过否则、5 自增
	// （否则分支为空，不占步）
	if len(flat) != 6 {
		t.Fatalf("展开后应 6 步，实际 %d:\n%+v", len(flat), flat)
	}
	// 条件不成立时跳 5（空否则位置 = 自增步）
	if !strings.Contains(flat[2].Script, "resp.go(5)") {
		t.Fatalf("条件应跳到 5:\n%s", flat[2].Script)
	}
	// 循环判断到次数跳 6（末尾，直接结束）
	if !strings.Contains(flat[1].Script, "resp.go(6)") {
		t.Fatalf("循环判断应跳到 6:\n%s", flat[1].Script)
	}
}

// TestCompileRejectsBadLoop 非法循环次数要报错。
func TestCompileRejectsBadLoop(t *testing.T) {
	for _, times := range []string{"0", "-1", "abc", ""} {
		_, err := Compile([]model.JobStep{
			{Action: "loop", Args: map[string]string{"times": times},
				Children: []model.JobStep{{Action: "wait", Args: map[string]string{"ms": "1"}}}},
		}, "demo")
		if err == nil {
			t.Fatalf("times=%q 应被拒绝", times)
		}
	}
}

// TestCompileRejectsEmptyStep 空步骤要报错。
func TestCompileRejectsEmptyStep(t *testing.T) {
	if _, err := Compile([]model.JobStep{{}}, "demo"); err == nil {
		t.Fatal("空步骤应被拒绝")
	}
}

// TestRenderRead 读取点位动作把值写进流程变量。
func TestRenderRead(t *testing.T) {
	got, err := Render("read", map[string]string{
		"model": "1", "point": "V", "field": "value", "variable": "v",
	})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(got, `ctx.getModel("1")`) {
		t.Fatalf("应读取模型:\n%s", got)
	}
	if !strings.Contains(got, `m.points["V"]`) {
		t.Fatalf("应取指定点位:\n%s", got)
	}
	if !strings.Contains(got, `ctx.set("v", tostring(p.value))`) {
		t.Fatalf("应把值写进变量:\n%s", got)
	}
	if !strings.HasSuffix(strings.TrimSpace(got), "return resp.ok()") {
		t.Fatalf("应以 resp.ok() 结束:\n%s", got)
	}
}

// TestRenderRejectsBadSelect select 参数不在允许集合内要报错。
//
// select 的值是直接拼进代码的，不做校验就等于允许注入任意 Lua。
func TestRenderRejectsBadSelect(t *testing.T) {
	_, err := Render("read", map[string]string{
		"model": "1", "point": "V",
		"field":    `value) os.execute("rm -rf /`,
		"variable": "v",
	})
	if err == nil {
		t.Fatal("非法 select 取值应被拒绝")
	}
}

// ---- 脚本按名字触发任务 ----

// TestMergeParams 任务默认参数与脚本入参合并，后者覆盖同名键。
func TestMergeParams(t *testing.T) {
	got, err := mergeParams(`{"a":1,"b":"x"}`, map[string]any{"b": "y", "c": []any{1.0, 2.0}})
	if err != nil {
		t.Fatalf("合并失败: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("结果不是 JSON: %v", err)
	}
	if m["a"] != 1.0 {
		t.Fatalf("默认参数应保留: %v", m)
	}
	if m["b"] != "y" {
		t.Fatalf("脚本入参应覆盖默认值: %v", m["b"])
	}
	if arr, ok := m["c"].([]any); !ok || len(arr) != 2 {
		t.Fatalf("数组入参应原样保留: %v", m["c"])
	}
}

// TestMergeParamsBadBase 默认参数不是对象时不影响脚本入参。
func TestMergeParamsBadBase(t *testing.T) {
	got, err := mergeParams(`not-json`, map[string]any{"k": "v"})
	if err != nil {
		t.Fatalf("合并失败: %v", err)
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(got), &m)
	if m["k"] != "v" {
		t.Fatalf("脚本入参应生效: %v", m)
	}
}

// TestTriggerByName 脚本按名字触发任务，并把对象入参带进执行。
func TestTriggerByName(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	sch := NewScheduler(store, db, time.Second)

	now := at("2026-03-02 10:00:00")
	newJob(t, store, now, &model.Job{
		Name: "夜间巡检", Params: `{"mode":"auto"}`,
		Steps:   `[{"des":"local","script":"return resp.ok()"}]`,
		Trigger: "manual", Enabled: true,
	})

	seq, err := sch.TriggerByName("夜间巡检", map[string]any{"cabinet": 3.0})
	if err != nil {
		t.Fatalf("触发失败: %v", err)
	}
	if seq == "" {
		t.Fatal("应返回执行标识")
	}

	var mb model.MainBranch
	if err := db.Where("seq = ?", seq).First(&mb).Error; err != nil {
		t.Fatalf("找不到执行记录: %v", err)
	}

	var params map[string]any
	if err := json.Unmarshal([]byte(mb.Params), &params); err != nil {
		t.Fatalf("执行参数不是 JSON: %v (%q)", err, mb.Params)
	}
	if params["cabinet"] != 3.0 {
		t.Fatalf("脚本入参没带进执行: %v", params)
	}
	if params["mode"] != "auto" {
		t.Fatalf("任务默认参数丢了: %v", params)
	}
}

// TestTriggerByNameUnknown 名字不存在要报错，别静默什么都不做。
func TestTriggerByNameUnknown(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	sch := NewScheduler(store, db, time.Second)

	if _, err := sch.TriggerByName("不存在", nil); err == nil {
		t.Fatal("未知任务应报错")
	}
}

// TestTriggerByNameIsNonBlocking runJob 是"投递即返回"，不等执行完。
//
// 这不是随手的选择：引擎默认 MaxConcurrent=1，如果脚本里阻塞等待，
// 新任务排在当前任务后面永远等不到 —— 直接死锁。
func TestTriggerByNameIsNonBlocking(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	sch := NewScheduler(store, db, time.Second)

	now := at("2026-03-02 10:00:00")
	newJob(t, store, now, &model.Job{
		Name: "长流程",
		// 多步骤：真执行起来要跑一会儿
		Steps:   `[{"des":"local","script":"return resp.ok()"},{"des":"local","script":"return resp.ok()"}]`,
		Trigger: "manual", Enabled: true,
	})

	start := time.Now()
	seq, err := sch.TriggerByName("长流程", map[string]any{"x": 1.0})
	cost := time.Since(start)

	if err != nil {
		t.Fatalf("触发失败: %v", err)
	}
	// 投递只是写一条执行记录，不该等到跑完
	if cost > 100*time.Millisecond {
		t.Fatalf("触发耗时 %s，像是阻塞等待了", cost)
	}

	var mb model.MainBranch
	if err := db.Where("seq = ?", seq).First(&mb).Error; err != nil {
		t.Fatalf("找不到执行记录: %v", err)
	}
	if mb.Done {
		t.Fatal("刚投递就标记完成，说明是同步执行的")
	}
	if mb.Stage != 0 {
		t.Fatalf("还没开始执行，stage 应为 0，实际 %d", mb.Stage)
	}

	// 引擎扫描到之后才会推进
	if err := sch.Tick(now.Add(time.Second)); err != nil {
		t.Fatalf("Tick 失败: %v", err)
	}
	_ = db.Where("seq = ?", seq).First(&mb).Error
}

// TestWaitRun 等执行结束：完成即返回，超时给错误。
func TestWaitRun(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	sch := NewScheduler(store, db, time.Second)

	now := at("2026-03-02 10:00:00")
	newJob(t, store, now, &model.Job{
		Name: "开门", Steps: `[{"des":"local","script":"return resp.ok()"}]`,
		Trigger: "manual", Enabled: true,
	})

	seq, err := sch.TriggerByName("开门", nil)
	if err != nil {
		t.Fatalf("触发失败: %v", err)
	}

	// 还没跑完：应超时（这里给个很短的超时）
	if _, err := sch.WaitRun(seq, 100*time.Millisecond); err == nil {
		t.Fatal("未完成时应超时")
	}

	// 标记完成后应立即返回
	if err := db.Model(&model.MainBranch{}).Where("seq = ?", seq).Updates(map[string]any{
		"done": true, "code": 0,
	}).Error; err != nil {
		t.Fatalf("标记完成失败: %v", err)
	}
	mb, err := sch.WaitRun(seq, 2*time.Second)
	if err != nil {
		t.Fatalf("等待失败: %v", err)
	}
	if !mb.Done || mb.Code != 0 {
		t.Fatalf("结果不对: done=%v code=%d", mb.Done, mb.Code)
	}
}

// TestWaitRunCapsTimeout 超时上限 1 分钟，防止一条异常帧把入站卡太久。
func TestWaitRunCapsTimeout(t *testing.T) {
	db := openDB(t)
	store, _ := NewStore(db)
	sch := NewScheduler(store, db, time.Second)

	// 把上限压到 200ms，验证"传入的超时被上限截住"
	old := maxWaitRun
	maxWaitRun = 200 * time.Millisecond
	t.Cleanup(func() { maxWaitRun = old })

	start := time.Now()
	_, err := sch.WaitRun("does-not-exist", 10*time.Minute)
	cost := time.Since(start)

	if err == nil {
		t.Fatal("应超时")
	}
	if cost > 2*time.Second {
		t.Fatalf("耗时 %s，说明没有把超时上限收住", cost)
	}
}

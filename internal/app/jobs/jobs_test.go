package jobs

import (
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
		{Name: "bad2", Steps: `[{"script":"x"}]`, Trigger: "interval", IntervalSec: 1},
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

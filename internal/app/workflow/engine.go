// Package workflow 是 Lua 编排运行时。
//
// 它不承载业务序列：业务流程是数据（MainBranch 的步骤 + 每步一段 Lua 脚本），
// 本包只负责"把流程跑起来"——调度、并发、超时、重试、状态推进、崩溃隔离。
//
// 由原 internal/branch/branch.go 提升而来。数据库表结构（main_branches /
// fork_branches）与 Lua 返回契约（status 0 / -100 / -200）均保持不变，
// 现场数据与脚本零改动。
//
// 相对原实现修复了三个会导致**丢单**的缺陷：
//
//  1. 重试计数改为"每次真实失败 +1"。原实现在每轮扫描（50ms）都 +1，
//     使 MaxRetry 在亚秒级被耗尽，重试形同虚设。
//  2. panic 按 Run 隔离。原实现一次 recover 会把所有 done=false 的在途
//     订单直接置为完成并通知，一个异常丢掉全部在途订单。
//  3. 扫描改为定时器驱动（默认 1s）。原实现 50ms 忙轮询 + 每轮全表
//     Preload，SQLite 持续被无谓打满。
package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"trcb/logger"
	"trcb/model"

	"gorm.io/gorm"
)

var log = logger.WithField("Workflow⏱", "编排引擎")

// CommandChannel 是引擎对北向通道的最小依赖。
// trcb.BranchChannel 结构上满足它。
type CommandChannel interface {
	ReciveChan() chan *model.MainBranch
	Notice(payload []byte) error
}

// StepExecutor 执行一个编排步骤（一段 Lua 脚本）。
// trcb.Execution 结构上满足它。
//
// 返回值与 lua/resp.lua 的契约一一对应：
//
//	ok=true,  stage<0  -> 正常完成
//	ok=true,  stage>=0 -> 跳转到 stage 步（resp.go）
//	ok=false, err=nil  -> 脚本返回失败（status 非 0 且非 -100/-200）
//	err!=nil           -> Abort（resp.abort）或运行时错误
type StepExecutor interface {
	Exec(des string, payload string, params map[string]string) (ok bool, result string, stage int, err error)
}

// Options 引擎参数。零值可用，全部有默认值。
type Options struct {
	// ScanInterval 扫描待执行任务的间隔，默认 1s。
	// 原实现是 50ms 忙轮询，这里放慢到 1s 并改为定时器驱动。
	ScanInterval time.Duration
	// GCInterval 清理已完成任务的间隔，默认 48h。
	GCInterval time.Duration
	// DrainTimeout 退出时等待在途任务的上限，默认 10s。
	DrainTimeout time.Duration
	// MaxConcurrent 同时执行的 Run 数量，默认 1（保持原有串行语义）。
	// 调大之前请确认 SQLite 已开启 WAL，否则并发写会锁库。
	MaxConcurrent int
	// KeepScripts 上送通知时是否保留脚本正文。
	// 原实现依据 Local.Log == "debug" 决定，由装配处计算后传入。
	KeepScripts bool
	// OnRestart 收到 Opt==9999（远程重启）时的回调。nil 表示忽略。
	OnRestart func()

	// RetryBase 重试退避的基准间隔，默认 2s。
	//
	// 原来是"下一次扫描（1s）就重试"，MaxRetry=3 也只有约 3 秒容忍度：
	// 设备短暂离线 5 秒，任务就被判死。改成指数退避后 3 次重试约 14 秒。
	RetryBase time.Duration
	// RetryMax 单次退避上限，默认 60s。
	RetryMax time.Duration
	// HistoryTTL 已完成任务的保留时长，默认 24h，超时后由 gc 清理。
	HistoryTTL time.Duration
}

func (o Options) withDefaults() Options {
	if o.ScanInterval <= 0 {
		o.ScanInterval = time.Second
	}
	if o.GCInterval <= 0 {
		o.GCInterval = time.Hour
	}
	if o.RetryBase <= 0 {
		o.RetryBase = 2 * time.Second
	}
	if o.RetryMax <= 0 {
		o.RetryMax = 60 * time.Second
	}
	if o.HistoryTTL <= 0 {
		o.HistoryTTL = 24 * time.Hour
	}
	if o.DrainTimeout <= 0 {
		o.DrainTimeout = 10 * time.Second
	}
	if o.MaxConcurrent <= 0 {
		o.MaxConcurrent = 1
	}
	return o
}

// Engine 是编排运行时。
type Engine struct {
	db   *gorm.DB
	ch   CommandChannel
	exec StepExecutor
	opt  Options

	mu sync.Mutex
	// inflight 正在执行的 Run，防止同一任务被重复启动
	inflight map[uint]*model.MainBranch
	// sem 并发闸门（跨多次 RunOnce 有效）
	sem chan struct{}
	// wg 用于测试与优雅退出时等待在途任务
	wg sync.WaitGroup
}

// NewEngine 创建引擎，并确保表已迁移。
func NewEngine(db *gorm.DB, ch CommandChannel, exec StepExecutor, opt Options) *Engine {
	db.AutoMigrate(&model.MainBranch{})
	db.AutoMigrate(&model.ForkBranch{})
	opt = opt.withDefaults()
	return &Engine{
		db:       db,
		ch:       ch,
		exec:     exec,
		opt:      opt,
		inflight: make(map[uint]*model.MainBranch),
		sem:      make(chan struct{}, opt.MaxConcurrent),
	}
}

// Start 启动调度循环，ctx 取消后退出。
//
// 与旧实现的差异：不再 50ms 忙轮询。循环只由三种事件驱动：
// 定时扫描、北向新指令、GC 定时器。
func (e *Engine) Start(ctx context.Context) {
	scan := time.NewTicker(e.opt.ScanInterval)
	defer scan.Stop()
	gc := time.NewTicker(e.opt.GCInterval)
	defer gc.Stop()

	var recv chan *model.MainBranch
	if e.ch != nil {
		recv = e.ch.ReciveChan()
	}

	// 启动即扫一遍：接管上个进程遗留的在途任务
	e.RunOnce(ctx)

	for {
		select {
		case <-ctx.Done():
			// 退出前等在途任务跑完，别把执行到一半的流程硬切断。
			// 等不到就放弃（进程要能退），日志说清楚还剩几条。
			if !e.WaitTimeout(e.opt.DrainTimeout) {
				log.Warnf("退出时仍有 %d 个任务未完成，已超时放弃", e.inflightCount())
			}
			return

		case req, ok := <-recv:
			if !ok {
				// 通道关闭后不再 select 它，避免空转
				recv = nil
				continue
			}
			e.accept(req)
			e.RunOnce(ctx)

		case <-scan.C:
			e.RunOnce(ctx)

		case <-gc.C:
			e.gc()
		}
	}
}

// WaitTimeout 等待在途任务结束，最多等 d。
//
// 返回 true 表示全部结束，false 表示超时。
func (e *Engine) WaitTimeout(d time.Duration) bool {
	if d <= 0 {
		d = 10 * time.Second
	}
	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// inflightCount 当前在途任务数。
func (e *Engine) inflightCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.inflight)
}

// RunOnce 扫描并推进一轮待执行任务。导出供测试与运维手动触发。
func (e *Engine) RunOnce(ctx context.Context) {
	if err := ctx.Err(); err != nil {
		return
	}

	runs := e.pending()

	e.mu.Lock()
	defer e.mu.Unlock()

	for _, run := range runs {
		if _, busy := e.inflight[run.ID]; busy {
			continue // 同一任务不重复启动
		}

		e.inflight[run.ID] = run
		e.wg.Add(1)
		go func(r *model.MainBranch) {
			// 并发闸门放在协程里：本轮所有待执行任务都会启动，
			// 但真正并行数受 MaxConcurrent 限制，调度循环本身不被阻塞。
			e.sem <- struct{}{}
			defer func() {
				<-e.sem
				e.mu.Lock()
				delete(e.inflight, r.ID)
				e.mu.Unlock()
				e.wg.Done()
			}()
			e.execRun(ctx, r)
		}(run)
	}
}

// ActiveRuns 返回本轮的待执行任务快照，供 Lua 的 getBachAll 使用。
func (e *Engine) ActiveRuns() []*model.MainBranch {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]*model.MainBranch, 0, len(e.inflight))
	for _, r := range e.inflight {
		out = append(out, r)
	}
	return out
}

// Wait 等待所有在途任务结束。测试与优雅退出使用。
func (e *Engine) Wait() { e.wg.Wait() }

// pending 读取所有未完成的 Run。
func (e *Engine) pending() []*model.MainBranch {
	var runs []*model.MainBranch
	now := time.Now().UnixMilli()
	if err := e.db.Where("done = ? AND next_try_ts <= ?", false, now).
		Preload("Branch").Find(&runs).Error; err != nil {
		log.Errorf("查询待执行任务失败: %v", err)
		return nil
	}
	return runs
}

// execRun 推进单个 Run。panic 只终结它自己，不影响其他在途订单。
func (e *Engine) execRun(ctx context.Context, run *model.MainBranch) {
	defer func() {
		if r := recover(); r != nil {
			// 缺陷 2：原实现会在这里把所有 done=false 的订单一起置完成。
			// 现在只让当前这一单 Crash。
			log.Errorf("任务 seq=%s 执行 panic: %v", run.Seq, r)
			e.crash(run, fmt.Sprintf("panic: %v", r))
		}
	}()
	e.advance(ctx, run)
}

// advance 从一个 Run 的当前 Stage 开始逐步推进。
func (e *Engine) advance(ctx context.Context, run *model.MainBranch) {
	steps := run.Branch
	sort.SliceStable(steps, func(i, j int) bool {
		return steps[i].Index < steps[j].Index
	})

	for i := int(run.Stage); i < len(steps); i++ {
		if err := ctx.Err(); err != nil {
			return
		}
		step := steps[i]

		// 注意：这里刻意保留原实现的取值方式（依据扫描时的 Stage 判断，
		// 而不是依据循环变量 i）。改动它会让现场脚本收到与以往不同的
		// preResult，属于独立的兼容性决策，不在本次修复范围内。
		preResult := "{}"
		if run.Stage != 0 && i > 0 {
			preResult = steps[i-1].Result
		}

		// 跳过空步骤（原实现如此，并记录 result=skip）
		if step.Script == "" {
			if err := e.completeStep(run, step, "skip"); err != nil {
				log.Errorf("任务 seq=%s 跳过步骤失败: %v", run.Seq, err)
				return
			}
			e.notice(run) // 每一步完成都要通知北向，与改造前一致
			continue
		}

		params := map[string]string{
			"mainParms": run.Params,
			"preResult": preResult,
			"curParms":  step.Params,
			// 幂等键：同一任务同一步骤的所有重试都用同一个值。
			// 路由器会把它取走当 DispatchPayload.IdemKey，不透传给脚本。
			stepKeyParam: fmt.Sprintf("%s#%d", run.Seq, step.Index),
		}
		if params["mainParms"] == "" {
			params["mainParms"] = "{}"
		}
		if params["curParms"] == "" {
			params["curParms"] = "{}"
		}

		ok, result, gotoStage, err := e.exec.Exec(step.Des, step.Script, params)

		if err != nil {
			// Abort（resp.abort）或执行器自身错误：立即 Crash，与原实现一致
			e.crashStep(run, step, err.Error())
			return
		}
		if !ok {
			// 脚本返回失败：这是一个**真实失败**，重试计数只在这里 +1
			e.failStep(run, step, result)
			return
		}
		if gotoStage >= 0 {
			// resp.go(stage)：跳到指定步骤
			if err := e.gotoStep(run, step, result, uint(gotoStage)); err != nil {
				log.Errorf("任务 seq=%s 跳转失败: %v", run.Seq, err)
			}
			return
		}
		if err := e.completeStep(run, step, result); err != nil {
			log.Errorf("任务 seq=%s 记录步骤结果失败: %v", run.Seq, err)
			return
		}
		// 逐步通知：北向系统依赖步骤级的进度更新判断超时/进度
		e.notice(run)
	}

	// 所有步骤走完
	e.finish(run, model.Ok)
}

// ---- 状态写入（全部使用事务，避免 Stage 与 Result 错位）----

func (e *Engine) completeStep(run *model.MainBranch, step *model.ForkBranch, result string) error {
	err := e.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(step).Updates(map[string]any{
			"result": result,
			"status": 0,
		}).Error; err != nil {
			return err
		}
		return tx.Model(run).Updates(map[string]any{
			"stage":       step.Index,
			"next_try_ts": 0, // 成功后清掉退避
		}).Error
	})
	if err != nil {
		return err
	}
	run.Stage = step.Index
	step.Result = result
	return nil
}

func (e *Engine) gotoStep(run *model.MainBranch, step *model.ForkBranch, result string, stage uint) error {
	err := e.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(step).Update("result", result).Error; err != nil {
			return err
		}
		return tx.Model(run).Updates(map[string]any{
			"stage":       stage,
			"next_try_ts": 0, // 跳转成功即算有进展，清掉旧的退避
		}).Error
	})
	if err != nil {
		return err
	}
	run.Stage = stage
	step.Result = result
	return nil
}

// failStep 记录一次真实失败，并按 MaxRetry 决定是否放弃。
//
// 缺陷 1 的修复点：计数只在失败时 +1，不再每轮扫描都 +1。
// stepKeyParam 引擎与路由器之间的内部参数：步骤幂等键。
//
// 用 __ 前缀避开脚本可见的常规入参；路由器取走后会删掉，
// 不会出现在 Lua 的 params 里。
const stepKeyParam = "__stepKey"

// maxHardRetries 单步重试的硬上限（MaxRetry=0 时生效）。
const maxHardRetries = 20

// retryDelay 指数退避：2s、4s、8s… 上限 RetryMax。
func (e *Engine) retryDelay(retry uint) time.Duration {
	if retry <= 1 {
		return e.opt.RetryBase
	}
	if retry > 20 {
		return e.opt.RetryMax
	}
	d := e.opt.RetryBase << (retry - 1)
	if d <= 0 || d > e.opt.RetryMax {
		return e.opt.RetryMax
	}
	return d
}

func (e *Engine) failStep(run *model.MainBranch, step *model.ForkBranch, reason string) {
	run.Retry++
	// MaxRetry=0 表示"不限次数"，但仍要有个硬上限：
	// 万一目标是写错的（虽然配置错误已经按永久错误处理），
	// 也不能让一条任务无限重试下去。
	exhausted := (run.MaxRetry > 0 && run.Retry > run.MaxRetry) || run.Retry >= maxHardRetries

	var nextTry int64
	if !exhausted {
		nextTry = time.Now().Add(e.retryDelay(run.Retry)).UnixMilli()
	}

	err := e.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(step).Updates(map[string]any{
			"result": reason,
			"status": 1,
		}).Error; err != nil {
			return err
		}
		if !exhausted {
			return tx.Model(run).Updates(map[string]any{
				"retry":       run.Retry,
				"next_try_ts": nextTry,
			}).Error
		}
		if err := tx.Model(run).Update("retry", run.Retry).Error; err != nil {
			return err
		}
		return tx.Model(run).Updates(map[string]any{
			"done": true,
			"code": model.Crash,
		}).Error
	})
	if err != nil {
		log.Errorf("任务 seq=%s 记录失败状态出错: %v", run.Seq, err)
		return
	}

	if exhausted {
		log.Errorf("任务 seq=%s 已重试 %d 次，放弃", run.Seq, run.Retry)
		run.Done = true
		run.Code = model.Crash
		e.notice(run)
		return
	}
	log.Errorf("任务 seq=%s 第 %d 次失败，稍后重试: %s", run.Seq, run.Retry, reason)
}

// crashStep 因 Abort / 执行器错误立即终结。
func (e *Engine) crashStep(run *model.MainBranch, step *model.ForkBranch, reason string) {
	err := e.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(step).Updates(map[string]any{
			"result": reason,
			"status": 1,
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(run).Update("stage", step.Index).Error; err != nil {
			return err
		}
		return tx.Model(run).Updates(map[string]any{
			"done": true,
			"code": model.Crash,
		}).Error
	})
	if err != nil {
		log.Errorf("任务 seq=%s 记录异常失败出错: %v", run.Seq, err)
		return
	}
	run.Done = true
	run.Code = model.Crash
	run.Stage = step.Index
	e.notice(run)
}

// crash 因 panic 终结单个 Run。
func (e *Engine) crash(run *model.MainBranch, reason string) {
	if err := e.db.Model(run).Updates(map[string]any{
		"done":   true,
		"code":   model.Crash,
		"result": reason,
	}).Error; err != nil {
		log.Errorf("任务 seq=%s panic 后落库失败: %v", run.Seq, err)
	}
	run.Done = true
	run.Code = model.Crash
	e.notice(run)
}

// finish 正常完成。
func (e *Engine) finish(run *model.MainBranch, code uint16) {
	if err := e.db.Model(run).Update("done", true).Error; err != nil {
		log.Errorf("任务 seq=%s 标记完成失败: %v", run.Seq, err)
		return
	}
	run.Done = true
	run.Code = code
	e.notice(run)
}

// ---- 入向 ----

// accept 接收一条北向指令。
func (e *Engine) accept(req *model.MainBranch) {
	if req == nil {
		return
	}
	if err := e.db.Create(req).Error; err != nil {
		// 常见原因：Seq 唯一索引冲突（同一订单重复下发）
		log.Errorf("创建任务失败 seq=%s: %v", req.Seq, err)
		return
	}

	switch req.Opt {
	case 1:
		// 关闭订单：必须立即置完成，否则可能出现"关闭比创建先到"
		e.markDone(req)
	case 9999:
		// 远程重启
		e.markDone(req)
		if e.opt.OnRestart != nil {
			time.AfterFunc(2*time.Second, e.opt.OnRestart)
		}
	}
}

func (e *Engine) markDone(req *model.MainBranch) {
	if err := e.db.Model(&model.MainBranch{}).
		Where("seq = ?", req.Seq).Update("done", true).Error; err != nil {
		log.Errorf("任务 seq=%s 置完成失败: %v", req.Seq, err)
		return
	}
	req.Done = true
	e.notice(req)
}

// ---- 出向 ----

// notice 通知北向当前任务状态。
func (e *Engine) notice(run *model.MainBranch) {
	if e.ch == nil {
		return
	}
	// 系统内部任务（如通道定时上报）不产生平台通知，
	// 否则每次上报的"任务完成"都会广播到所有平台。
	if run.Silent {
		return
	}

	var fresh model.MainBranch
	if err := e.db.Preload("Branch").First(&fresh, run.ID).Error; err != nil {
		log.Errorf("通知前读取任务失败 seq=%s: %v", run.Seq, err)
		return
	}

	if !e.opt.KeepScripts {
		for _, v := range fresh.Branch {
			v.Script = ""
		}
	}

	payload, err := json.Marshal(&fresh)
	if err != nil {
		log.Errorf("任务 seq=%s 序列化失败: %v", run.Seq, err)
		return
	}
	if err := e.ch.Notice(payload); err != nil {
		log.Errorf("任务 seq=%s 通知失败: %v", run.Seq, err)
	}
}

// ---- 清理 ----

// gc 清理已完成的历史任务。
// GCOnce 手动触发一次历史清理。测试与运维使用。
func (e *Engine) GCOnce() { e.gc() }

func (e *Engine) gc() {
	cutoff := time.Now().Add(-e.opt.HistoryTTL)

	var done []*model.MainBranch
	if err := e.db.Where("done = ? AND updated_at < ?", true, cutoff).
		Preload("Branch").Find(&done).Error; err != nil {
		log.Errorf("清理任务时查询失败: %v", err)
		return
	}
	for _, run := range done {
		for _, fork := range run.Branch {
			e.db.Unscoped().Delete(fork)
		}
		e.db.Unscoped().Delete(run)
	}
	if len(done) > 0 {
		log.Infof("清理已完成任务 %d 条（保留 %s）", len(done), e.opt.HistoryTTL)
	}
}

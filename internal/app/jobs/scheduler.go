package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"trcb/logger"
	"trcb/model"

	"gorm.io/gorm"
)

var schedLog = logger.WithField("Jobs⏰", "scheduler")

// Scheduler 按任务定义的触发方式生成执行记录。
//
// 它不经过北向下发通道：直接把一次执行写进 branch.db，
// 由编排引擎的扫描线程接管。这就是"编排与命令下发解耦"的落点。
type Scheduler struct {
	store *Store
	db    *gorm.DB
	tick  time.Duration
}

// NewScheduler 创建调度器。tick<=0 用 1s。
func NewScheduler(store *Store, db *gorm.DB, tick time.Duration) *Scheduler {
	if tick <= 0 {
		tick = time.Second
	}
	return &Scheduler{store: store, db: db, tick: tick}
}

// Start 启动调度循环。
func (s *Scheduler) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(s.tick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				if err := s.Tick(now); err != nil {
					schedLog.Errorf("调度失败: %v", err)
				}
			}
		}
	}()
	schedLog.Infof("任务调度已启动（检查间隔 %s）", s.tick)
}

// Tick 推进一次调度。导出便于测试与运维手动触发。
func (s *Scheduler) Tick(now time.Time) error {
	due, err := s.store.Due(now)
	if err != nil {
		return err
	}

	for i := range due {
		job := &due[i]
		seq, err := s.Launch(job, now)
		if err != nil {
			schedLog.Errorf("任务 %s 触发失败: %v", job.Name, err)
			continue
		}

		var nextTs int64
		if next, ok := NextRun(job.Trigger, job.IntervalSec, job.Cron, now); ok {
			nextTs = next.Unix()
		}
		if err := s.store.MarkRun(job.ID, now.Unix(), nextTs); err != nil {
			schedLog.Errorf("任务 %s 记录触发时间失败: %v", job.Name, err)
		}

		schedLog.Infof("任务 %s 已触发 → %s", job.Name, seq)
	}
	return nil
}

// Launch 立即生成一次执行（手动触发也走这里）。
//
// 返回这次执行的 Seq；执行本身由编排引擎推进。
func (s *Scheduler) Launch(job *model.Job, now time.Time) (string, error) {
	var steps []model.JobStep
	if job.Steps != "" {
		if err := json.Unmarshal([]byte(job.Steps), &steps); err != nil {
			return "", fmt.Errorf("步骤定义解析失败: %w", err)
		}
	}
	if len(steps) == 0 {
		return "", errors.New("任务没有步骤")
	}

	seq := fmt.Sprintf("job-%s-%d", job.Name, now.UnixNano())

	mb := &model.MainBranch{
		Seq:      seq,
		MaxRetry: job.MaxRetry,
		Params:   job.Params,
		Silent:   job.Silent,
	}
	for i, st := range steps {
		mb.Branch = append(mb.Branch, &model.ForkBranch{
			Index:  uint(i),
			Des:    st.Des,
			Script: st.Script,
			Params: st.Params,
		})
	}

	if err := s.db.Create(mb).Error; err != nil {
		return "", err
	}
	return seq, nil
}

// TriggerNow 手动执行一次，不改变排期。
func (s *Scheduler) TriggerNow(id uint, now time.Time) (string, error) {
	job, err := s.store.Get(id)
	if err != nil {
		return "", err
	}
	seq, err := s.Launch(&job, now)
	if err != nil {
		return "", err
	}
	_ = s.store.MarkRun(job.ID, now.Unix(), job.NextRunAt)
	return seq, nil
}

// TriggerByName 按任务名触发一次执行，params 为对象入参。
//
// 脚本里写成 ctx.runJob("夜间巡检", { cabinet = 3 })，
// 这样协议帧就能触发一段可编排的复杂控制，而不是把控制逻辑写死在脚本里。
//
// 入参会和任务定义里的默认参数合并（脚本传的优先）。
func (s *Scheduler) TriggerByName(name string, params map[string]any) (string, error) {
	job, err := s.store.ByName(name)
	if err != nil {
		return "", fmt.Errorf("没有名为 %q 的任务: %w", name, err)
	}

	if len(params) > 0 {
		merged, err := mergeParams(job.Params, params)
		if err != nil {
			return "", err
		}
		job.Params = merged
	}

	return s.Launch(&job, time.Now())
}

// maxWaitRun 单次等待的硬上限。做成变量便于测试把时间压短。
var maxWaitRun = time.Minute

// ErrWaitTimeout 等执行结果超时。
var ErrWaitTimeout = errors.New("等待任务执行超时")

// WaitRun 等待一次执行结束，最多等 timeout。
//
// 只给 app 层的入站处理用（请求/应答型协议要拿到结果才能回帧）。
// 不能在步骤脚本里调用：引擎的并发闸门是整个 Run 持有的，
// 步骤里等待子任务会把自己的闸门拿着不放，子任务永远起不来。
func (s *Scheduler) WaitRun(seq string, timeout time.Duration) (model.MainBranch, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if timeout > maxWaitRun {
		timeout = maxWaitRun // 上限：别让一条异常帧把入站处理卡死太久
	}

	deadline := time.Now().Add(timeout)
	var mb model.MainBranch
	for {
		mb = model.MainBranch{}
		err := s.db.Where("seq = ?", seq).First(&mb).Error
		if err == nil && mb.Done {
			return mb, nil
		}
		if time.Now().After(deadline) {
			return mb, ErrWaitTimeout
		}
		time.Sleep(50 * time.Millisecond)
	}
}

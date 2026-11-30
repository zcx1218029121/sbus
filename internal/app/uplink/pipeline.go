// Package uplink 是上行数据面：决定什么时候发、发什么、发到哪。
//
// 它只做四件事，且都不关心具体协议：
//
//	触发 trigger  定时全量 / 变化上报
//	组装 assemble 内置格式，或交给 Lua 脚本从原始采集值组装
//	路由 route    选择上报通道（可扩展为多通道并行）
//	接缝 seam     平台格式由 internal/seam 用 Lua 处理
//
// 传输细节（MQTT/HTTP、队列、重试、断线缓存）在 internal/north，
// 编排在 internal/app/workflow，这里只管"数据往哪走"。
package uplink

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"trcb"
	"trcb/internal/seam"
	"trcb/model"
)

// Logger 最小日志接口，与项目里用的 logrus.Entry 兼容。
type Logger interface {
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
}

// noopLogger 未注入日志时使用。
type noopLogger struct{}

func (noopLogger) Infof(string, ...any)  {}
func (noopLogger) Warnf(string, ...any)  {}
func (noopLogger) Errorf(string, ...any) {}

// Source 采集数据来源。trcb.StatusStorage 满足它。
type Source interface {
	All() []*trcb.Model
	Get(id string) (*trcb.Model, bool)
}

// Options 装配参数。
type Options struct {
	Settings *Holder
	Router   Router
	Source   Source
	// Gid 终端编号，写进报文的 gid 字段 / 交给组装脚本
	Gid string
	// Barrier 变化上报的过滤钩子（去抖、抑制等），可为 nil
	Barrier func([]*trcb.Model) []*trcb.Model
	// Fanout 按通道分别组装并发送。设置后 Pipeline 只负责触发，
	// 不再统一组装一遍——各通道的报文形状由通道自己决定。
	Fanout func(models []*trcb.Model) error
	Logger Logger
}

// Pipeline 上行数据面。
type Pipeline struct {
	opt Options
}

// New 创建上行数据面。
func New(opt Options) *Pipeline {
	if opt.Logger == nil {
		opt.Logger = noopLogger{}
	}
	return &Pipeline{opt: opt}
}

// Settings 当前配置；未注入持有者时返回零值。
func (p *Pipeline) Settings() Settings {
	if p.opt.Settings == nil {
		return Settings{}
	}
	return p.opt.Settings.Get()
}

// ---- 触发 ----

// RunFull 全量上报循环：按间隔把 FullModels 里的模型整包发出去。
//
// ctx 取消后退出（进程收到退出信号时用）。
func (p *Pipeline) RunFull(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}

		s := p.Settings()
		for _, id := range s.FullModels {
			if p.opt.Source == nil {
				break
			}
			data, ok := p.opt.Source.Get(id)
			if !ok {
				continue
			}
			if err := p.send(ctx, []*trcb.Model{data}); err != nil {
				p.opt.Logger.Errorf("全量上报失败 model=%s: %v", id, err)
			}
		}

		// 0 表示暂停全量上报，但仍要定期检查配置是否被打开
		interval := s.FullIntervalSec
		if interval == 0 {
			interval = 1
		}
		if p.wait(ctx, interval, func(x Settings) uint { return x.FullIntervalSec }) {
			continue // 等待期间配置变了，立即重来
		}
	}
}

// RunChange 变化上报循环：只发有变化的模型，跳过已走全量的模型。
func (p *Pipeline) RunChange(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		if ctx.Err() != nil {
			return
		}

		s := p.Settings()
		if s.ChangeIntervalSec == 0 {
			// 关闭变化上报：低频检查配置，避免空转
			if !sleepCtx(ctx, time.Second) {
				return
			}
			continue
		}

		if p.wait(ctx, s.ChangeIntervalSec, func(x Settings) uint { return x.ChangeIntervalSec }) {
			continue
		}
		if ctx.Err() != nil {
			return
		}

		list := p.collectChanges(s)
		if len(list) == 0 {
			continue
		}

		wg.Add(1)
		go func(list []*trcb.Model) {
			defer wg.Done()
			if err := p.send(ctx, list); err != nil {
				p.opt.Logger.Errorf("变化上报失败: %v", err)
			}
		}(list)
	}
}

// collectChanges 取有变化、且不属于全量范围的模型。
func (p *Pipeline) collectChanges(s Settings) []*trcb.Model {
	if p.opt.Source == nil {
		return nil
	}

	all := p.opt.Source.All()
	out := make([]*trcb.Model, 0, len(all))
	for _, m := range all {
		if s.HasModel(m.ID) {
			continue // 已由全量上报负责，避免重复
		}
		if len(m.Points) == 0 {
			continue
		}
		out = append(out, m)
	}

	if p.opt.Barrier != nil {
		out = p.opt.Barrier(out)
	}
	return out
}

// wait 等待 seconds 秒，期间每秒检查一次配置。
//
// 直接 time.Sleep 的问题：把间隔从 60 秒改小之后要等满 60 秒才生效，
// 页面上的"改完立即生效"就成了空话。分片等待让改动立刻打断本轮。
//
// 返回 true 表示等待期间配置变了（调用方应重新开始本轮）。
func (p *Pipeline) wait(ctx context.Context, seconds uint, pick func(Settings) uint) bool {
	for elapsed := uint(0); elapsed < seconds; elapsed++ {
		if !sleepCtx(ctx, time.Second) {
			return false
		}
		if pick(p.Settings()) != seconds {
			return true
		}
	}
	return false
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// ---- 组装 ----

// send 组装并投递。配了 Fanout 时由它按通道分别组装。
func (p *Pipeline) send(ctx context.Context, models []*trcb.Model) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if p.opt.Fanout != nil {
		return p.opt.Fanout(models)
	}

	msgs, err := p.assemble(models)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		for _, sink := range p.route(ctx, m) {
			if err := sink.Send(ctx, m.Topic, m.Payload); err != nil {
				return err
			}
		}
	}
	return nil
}

// assemble 生成待发送报文。
func (p *Pipeline) assemble(models []*trcb.Model) ([]Out, error) {
	s := p.Settings()
	if strings.TrimSpace(s.Script) != "" {
		return p.assembleWithScript(s.Script, models)
	}
	return p.assembleBuiltin(models)
}

// assembleWithScript 用脚本从**原始采集值**组装报文。
//
// 内置格式会把点位 ID 压成序号、丢掉 meta；平台字段一旦不是那个形状，
// 就只能在出站适配里对着序号猜。脚本拿到的是原始读数，可以直接映射。
func (p *Pipeline) assembleWithScript(script string, models []*trcb.Model) ([]Out, error) {
	return Assemble(script, models, p.opt.Gid)
}

// assembleBuiltin 内置固定格式：按 meta.type / meta.device 分组。
func (p *Pipeline) assembleBuiltin(models []*trcb.Model) ([]Out, error) {
	for _, m := range models {
		need := m.Points[:0]
		for _, pt := range m.Points {
			if pt.Er {
				need = append(need, pt)
			}
		}
		m.Points = need
	}

	rep := cleaning(models, p.opt.Gid)
	raw, err := json.Marshal(rep)
	if err != nil {
		return nil, err
	}
	return []Out{{Payload: raw}}, nil
}

func (p *Pipeline) route(ctx context.Context, msg Out) []Sink {
	if p.opt.Router == nil {
		return nil
	}
	return p.opt.Router.Route(ctx, msg)
}

// ---- 内置报文格式 ----

// cleaning 组装内置报文。保持与改造前完全一致的形状，避免平台侧回归。
func cleaning(md []*trcb.Model, gid string) *model.Repost {
	return &model.Repost{
		Gid:   gid,
		GTime: time.Now(),
		Data:  cleanGroupedData(groupData(md)),
	}
}

func groupData(models []*trcb.Model) map[string]map[string][]trcb.Point {
	grouped := make(map[string]map[string][]trcb.Point)
	for _, m := range models {
		for _, point := range m.Points {
			if !point.Er {
				continue
			}
			typeKey := point.Meta["type"]
			deviceKey := point.Meta["device"]
			if _, ok := grouped[typeKey]; !ok {
				grouped[typeKey] = make(map[string][]trcb.Point)
			}
			grouped[typeKey][deviceKey] = append(grouped[typeKey][deviceKey], point)
		}
	}
	return grouped
}

func cleanGroupedData(grouped map[string]map[string][]trcb.Point) []model.DataAll {
	var result []model.DataAll
	for _, points := range grouped {
		for key, list := range points {
			arr := make([]model.PArrys, 0, len(list))
			for i, pt := range list {
				arr = append(arr, model.PArrys{
					ID:     int16(i),
					TData:  pt.Name,
					Type:   model.Type(pt.Type),
					Name:   pt.Des,
					StrVal: pt.StrValue,
					Val:    pt.Value,
				})
			}
			name := ""
			if len(list) > 0 {
				name = list[0].Meta["g"]
			}
			result = append(result, model.DataAll{ID: key, Name: name, Points: arr})
		}
	}
	return result
}

// ErrNoSink 没有可用通道。装配阶段就该暴露，不要静默丢数据。
var ErrNoSink = errors.New("uplink: 没有可用的上报通道")

// Assemble 用脚本从原始采集值组装报文。
//
// 导出给"试运行"接口使用：页面改脚本时可以直接看到组出来的报文，
// 不必等下一轮上报。
func Assemble(script string, models any, gid string) ([]Out, error) {
	plain, err := seam.Plain(models)
	if err != nil {
		return nil, err
	}
	out, err := seam.RunOut(script, map[string]any{
		"models": plain,
		"gid":    gid,
		"now":    time.Now().Unix(),
	})
	if err != nil {
		return nil, err
	}
	msgs := make([]Out, 0, len(out))
	for _, o := range out {
		msgs = append(msgs, Out{Topic: o.Topic, Payload: o.Payload})
	}
	return msgs, nil
}

// SetFanout 后置设置"按通道分发"。装配时通道还没建好，只能装配完再挂。
func (p *Pipeline) SetFanout(f func(models []*trcb.Model) error) {
	p.opt.Fanout = f
}

// Assemble 用全局策略组装报文（内置格式或全局脚本）。
//
// 导出给装配层：没有自带脚本的通道复用它，避免两处各写一份。
func (p *Pipeline) Assemble(models []*trcb.Model) ([]Out, error) {
	return p.assemble(models)
}

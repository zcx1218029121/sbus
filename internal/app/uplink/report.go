package uplink

import (
	"context"
	"strconv"
	"sync"

	"trcb"
)

// ReportMode 上报模式。
const (
	// ModeAll 全量：把指定的（或全部）模型整包上送
	ModeAll = "all"
	// ModeChanged 变化：只上送自上次以来有变化的模型
	ModeChanged = "changed"
)

// lastSeen 变化上报用的上次快照。
var lastSeen = struct {
	sync.Mutex
	values map[string]string
}{values: map[string]string{}}

// ReportAll 全量上报。models 为空表示当前所有模型。
func (p *Pipeline) ReportAll(models []string) error {
	list := p.pick(models)
	if len(list) == 0 {
		return nil
	}
	return p.send(nil, list)
}

// ReportChanged 只上报有变化的模型。
//
// 与旧实现的差别：不再依赖全局的屏障过滤器，而是自己记上次的值。
// 这样调用方（任务）只关心"报变化"，不用知道全量范围怎么配。
func (p *Pipeline) ReportChanged() error {
	if p.opt.Source == nil {
		return nil
	}
	all := p.opt.Source.All()

	changed := make([]*trcb.Model, 0, len(all))
	lastSeen.Lock()
	for _, m := range all {
		if len(m.Points) == 0 {
			continue
		}
		dirty := false
		for _, pt := range m.Points {
			if !pt.Er {
				continue
			}
			key := m.ID + "." + pt.ID
			cur := strconv.FormatFloat(pt.Value, 'g', -1, 64) + "|" + pt.StrValue
			if lastSeen.values[key] != cur {
				lastSeen.values[key] = cur
				dirty = true
			}
		}
		if dirty {
			changed = append(changed, m)
		}
	}
	lastSeen.Unlock()

	if len(changed) == 0 {
		return nil
	}
	if p.opt.Barrier != nil {
		changed = p.opt.Barrier(changed)
	}
	if len(changed) == 0 {
		return nil
	}
	return p.send(nil, changed)
}

// pick 按模型 ID 取快照；为空时取全部。
func (p *Pipeline) pick(ids []string) []*trcb.Model {
	if p.opt.Source == nil {
		return nil
	}
	if len(ids) == 0 {
		all := p.opt.Source.All()
		out := make([]*trcb.Model, 0, len(all))
		for _, m := range all {
			if len(m.Points) > 0 {
				out = append(out, m)
			}
		}
		return out
	}

	out := make([]*trcb.Model, 0, len(ids))
	for _, id := range ids {
		if m, ok := p.opt.Source.Get(id); ok {
			out = append(out, m)
		}
	}
	return out
}

// ReportWith 用指定脚本组装并投递一次。
//
// 通道自己的定时上报用它：脚本从原始采集值"捞"出报文，只发这条通道。
// 脚本为空时用全局组装策略。
func (p *Pipeline) ReportWith(script string) error {
	if script == "" {
		return p.send(nil, p.pick(nil))
	}
	gid := p.opt.Gid
	msgs, err := Assemble(script, p.pick(nil), gid)
	if err != nil {
		return err
	}
	ctx := context.Background()
	for _, m := range msgs {
		for _, sink := range p.route(ctx, m) {
			if err := sink.Send(ctx, m.Topic, m.Payload); err != nil {
				return err
			}
		}
	}
	return nil
}

package bus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"trcb/internal/domain"
)

// Executor 本地步骤执行器，对应 trcb.Execution。
type Executor interface {
	Exec(des string, payload string, params map[string]string) (bool, string, int, error)
}

// stepKeyParam 与 workflow 包的约定一致：params 里的步骤幂等键。
// 两处都是内部常量，不对外暴露。
const stepKeyParam = "__stepKey"

// ErrPermanentTarget 目标写法本身错误（配置问题），重试无意义。
var ErrPermanentTarget = errors.New("bus: 步骤目标配置错误")

// Router 把编排步骤路由到本地或远端节点。
//
// 它实现的是与 trcb.Execution 完全相同的签名，因此可以直接替换掉引擎
// 现在的执行器，现场脚本与配置零改动 —— 变的只是 Des 的语义：
//
//	""/"local"   本节点执行（原来的默认行为）
//	"node:B"     派发到节点 B
//	"model:3"    按能力清单找到持有模型 3 的节点再派发
//	裸字符串 X    视为节点 ID（找不到就报错，不静默本地执行）
type Router struct {
	local   Executor
	hub     *Hub
	timeout time.Duration
}

// NewRouter 创建路由。hub 为 nil 表示当前不是 master，所有步骤本地执行。
func NewRouter(local Executor, hub *Hub, timeout time.Duration) *Router {
	if timeout <= 0 {
		timeout = DefaultCallTimeout
	}
	return &Router{local: local, hub: hub, timeout: timeout}
}

// Exec 实现 workflow.StepExecutor。
func (r *Router) Exec(des, payload string, params map[string]string) (bool, string, int, error) {
	target, remote, err := r.Resolve(des)
	if err != nil {
		// 配置写错（node: 后面为空、未知选择器、非法写法）属于永久错误：
		// 重试多久都不会好，必须立刻暴露。
		if errors.Is(err, ErrPermanentTarget) {
			return false, "", -1, err
		}
		// 目标暂时不可达（从机重启、还没连上来）按可重试失败处理，
		// 让引擎的退避机制等它回来。
		return false, err.Error(), -1, nil
	}
	// 幂等键由引擎放在 params 里；取走后不再传给脚本
	idem := ""
	if params != nil {
		if v, ok := params[stepKeyParam]; ok {
			idem = v
			delete(params, stepKeyParam)
		}
	}

	if !remote {
		return r.local.Exec(des, payload, params)
	}

	// 远端执行：超时交给 Call，兜底再加一层，防止 hub 内部异常时永久挂起
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout+2*time.Second)
	defer cancel()

	rp, err := r.hub.Call(ctx, target, domain.DispatchPayload{
		Script:  payload,
		Params:  params,
		IdemKey: idem,
	}, r.timeout)
	if err != nil {
		// 同上：派发失败是可重试的步骤失败，不是 Abort
		return false, fmt.Sprintf("派发到节点 %s 失败: %v", target, err), -1, nil
	}

	// 与 lua/resp.lua 的契约保持一致
	switch rp.Status {
	case 0:
		return true, string(rp.Payload), -1, nil
	case -200: // resp.go(stage)：跳转到指定步骤
		return true, string(rp.Payload), rp.Stage, nil
	case -100: // resp.abort
		return false, "", -1, errors.New("abort")
	case 1: // 脚本返回失败
		return false, string(rp.Payload), -1, nil
	default:
		msg := rp.Msg
		if msg == "" {
			msg = fmt.Sprintf("远端执行失败(code=%d)", rp.Status)
		}
		return false, "", -1, errors.New(msg)
	}
}

// Resolve 解析 Des 得到目标节点。
//
// remote=false 表示本地执行。
func (r *Router) Resolve(des string) (target domain.NodeID, remote bool, err error) {
	d := strings.TrimSpace(des)

	// 本地
	if d == "" || strings.EqualFold(d, "local") {
		return "", false, nil
	}

	// 不是 master 时没有远端可派发，一律本地执行（保持旧行为）
	if r.hub == nil {
		return "", false, nil
	}

	switch {
	case strings.HasPrefix(d, "node:"):
		id := domain.NodeID(strings.TrimPrefix(d, "node:"))
		if id == "" {
			return "", false, fmt.Errorf("%w: node: 后缺少节点名", ErrPermanentTarget)
		}
		return id, true, nil

	case strings.HasPrefix(d, "model:"):
		modelID := strings.TrimPrefix(d, "model:")
		node, ok := r.ownerOf(modelID)
		if !ok {
			return "", false, fmt.Errorf("没有节点持有模型 %q", modelID)
		}
		return node, true, nil

	default:
		// 裸字符串不再当作节点 ID：写法本身就错了，按永久错误处理，
		// 免得一个拼错的目标一直重试到重试耗尽。
		return "", false, fmt.Errorf("%w: 未知的步骤目标 %q（应写 local / node:<节点> / model:<模型>）",
			ErrPermanentTarget, d)
	}
}

// ownerOf 在成员表的能力清单里找持有该模型的节点。
func (r *Router) ownerOf(modelID string) (domain.NodeID, bool) {
	for _, p := range r.hub.Peers() {
		for _, it := range p.Inventory {
			if it.ModelID == modelID && it.Enabled {
				return p.ID, true
			}
		}
	}
	return "", false
}

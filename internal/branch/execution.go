package branch

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"trcb/internal/vm"
	"trcb/request"
	"trcb/response"

	"github.com/go-resty/resty/v2"
)

var _ Execution = (*LuaExecution)(nil)
var _ Execution = (*RestExecution)(nil)

// 传入0 创建单体式执行器 传入 1 执行分布式执行器
func NewExecution(model uint) Execution {
	if model == 0 {
		return &LuaExecution{}
	}
	return &RestExecution{cli: resty.New()}
}

// 執行器
type Execution interface {
	// 执行器
	Exec(des string, payload string, params map[string]string) (bool, string, int, error)
}

// lua 脚本执行器
type LuaExecution struct{}

// 脚本执行器
func (e *LuaExecution) Exec(des string, payload string, params map[string]string) (bool, string, int, error) {
	fun := vm.NewFun(payload, "", params)
	// 设置 lua 脚本的超时时间 如果存在执行时间超过 10 秒的线程就立刻结束 请考虑步骤的原子性
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := fun.DoWithContext(ctx)
	if err != nil {
		return false, "", -1, err
	} else {
		if v, ok := r["status"]; ok {
			result, err := json.Marshal(r)
			if err != nil {
				return false, "", -1, err
			}
			// 手动抛出异常 强制结束
			if v.(float64) == -100 {
				return false, "", -1, errors.New("abort")
			}
			if v.(float64) == -200 {
				if stage, ok := r["stage"]; ok {
					return true, "", int(stage.(float64)), nil
				}
				return true, "", -1, nil

			}

			return v.(float64) == 0, string(result), -1, nil
		} else {
			return false, "", -1, nil
		}
	}
}

// 为了减少 分布式分支管理的复杂度 补偿和tranin 方法由分支管理器 传递给分布式执行器
var (
	callPath = "/api/fun"
)

// 分布式http 执行器
type RestExecution struct {
	cli *resty.Client
}

// Exec implements Execution.
func (e *RestExecution) Exec(des string, payload string, params map[string]string) (bool, string, int, error) {
	req := &request.FunReq{Payload: payload, Params: params}
	resp := &response.FunResponse{}
	_, err := e.cli.R().SetBody(req).SetResult(&resp).Post(des + callPath)
	if err != nil {
		// 子设备无法连接立刻失败当前任务
		return false, err.Error(), 0, err
	}
	r := resp.Data
	if v, ok := r["status"]; ok {
		result, err := json.Marshal(r)
		if err != nil {
			return false, "", -1, err
		}
		// 手动抛出异常 强制结束
		if v.(float64) == -100 {
			return false, "", -1, errors.New("abort")
		}
		if v.(float64) == -200 {
			if stage, ok := r["stage"]; ok {
				return true, "", stage.(int), nil
			}
			return true, "", -1, nil

		}

		return v.(float64) == 0, string(result), 0, nil
	} else {
		return false, "", -1, nil
	}

}

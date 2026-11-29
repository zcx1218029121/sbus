package jobs

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"trcb/model"
)

// 嵌套动作 ID。
const (
	ActionIf   = "if"
	ActionLoop = "loop"
)

// Compile 把"带嵌套的步骤树"编译成编排引擎能执行的平铺步骤列表。
//
// 引擎只有 Index + resp.go(stage)，没有子流程概念。所以条件与循环
// 在编译期展开成"跳转"：
//
//	if     条件步骤跳到 then/else 起点，then 末尾再跳到 endif
//	loop   计数器置零 → 判断是否到次数（到则跳末尾）→ 循环体 → 计数+1 回跳
//
// 循环计数器放在流程参数库里，键带上任务名与循环序号；
// 调度器保证同一任务不会并发执行，所以不会串号。
func Compile(steps []model.JobStep, jobName string) ([]model.JobStep, error) {
	out := make([]model.JobStep, 0, len(steps)+4)
	loopSeq := 0
	if err := compileList(&out, steps, jobName, &loopSeq, 0); err != nil {
		return nil, err
	}
	return out, nil
}

func compileList(out *[]model.JobStep, steps []model.JobStep, jobName string, loopSeq *int, depth int) error {
	if depth > 8 {
		return errors.New("嵌套层级过深（最多 8 层）")
	}

	for _, st := range steps {
		switch st.Action {
		case ActionIf:
			if err := compileIf(out, st, jobName, loopSeq, depth); err != nil {
				return fmt.Errorf("条件判断: %w", err)
			}
		case ActionLoop:
			if err := compileLoop(out, st, jobName, loopSeq, depth); err != nil {
				return fmt.Errorf("循环: %w", err)
			}
		default:
			script := st.Script
			if st.Action != "" && st.Action != "script" {
				s, err := Render(st.Action, st.Args)
				if err != nil {
					return err
				}
				script = s
			}
			if strings.TrimSpace(script) == "" {
				return errors.New("存在空步骤（既没有动作也没有脚本）")
			}
			*out = append(*out, model.JobStep{
				Des: st.Des, Action: st.Action, Args: st.Args, Script: script, Params: st.Params,
			})
		}
	}
	return nil
}

// compileIf 展开条件判断。
func compileIf(out *[]model.JobStep, st model.JobStep, jobName string, loopSeq *int, depth int) error {
	cond, err := renderCond(st.Args)
	if err != nil {
		return err
	}

	condIdx := len(*out)
	*out = append(*out, model.JobStep{Des: st.Des, Action: ActionIf})

	thenIdx := len(*out)
	if err := compileList(out, st.Children, jobName, loopSeq, depth+1); err != nil {
		return err
	}

	// then 分支结束要跳过 else
	jumpIdx := len(*out)
	*out = append(*out, model.JobStep{Des: st.Des, Action: ActionIf})

	elseIdx := len(*out)
	if err := compileList(out, st.Else, jobName, loopSeq, depth+1); err != nil {
		return err
	}

	endIdx := len(*out)

	(*out)[condIdx].Script = fmt.Sprintf(`%s
if ok then return resp.go(%d) end
return resp.go(%d)`, cond, thenIdx, elseIdx)
	(*out)[jumpIdx].Script = fmt.Sprintf("return resp.go(%d)", endIdx)
	return nil
}

// renderCond 生成条件求值片段，结果放在局部变量 ok 里。
func renderCond(args map[string]string) (string, error) {
	key := strings.TrimSpace(args["key"])
	if key == "" {
		return "", errors.New("缺少变量名")
	}
	value := strings.TrimSpace(args["value"])
	op := strings.TrimSpace(args["op"])
	if op == "" {
		op = "eq"
	}

	head := fmt.Sprintf(`local t = ctx.get("%s")
local v = t.has and t.value or ""`, escapeLuaString(key))

	exp := `"` + escapeLuaString(value) + `"`

	switch op {
	case "eq":
		return head + "\nlocal ok = (v == " + exp + ")", nil
	case "neq":
		return head + "\nlocal ok = (v ~= " + exp + ")", nil
	case "gt", "ge", "lt", "le":
		sym := map[string]string{"gt": ">", "ge": ">=", "lt": "<", "le": "<="}[op]
		return fmt.Sprintf(`%s
local n = tonumber(v)
local e = tonumber(%s)
local ok = (n ~= nil and e ~= nil and n %s e)`, head, exp, sym), nil
	default:
		return "", fmt.Errorf("未知比较方式 %q（eq / neq / gt / ge / lt / le）", op)
	}
}

// compileLoop 展开定次数循环。
func compileLoop(out *[]model.JobStep, st model.JobStep, jobName string, loopSeq *int, depth int) error {
	times, err := strconv.Atoi(strings.TrimSpace(st.Args["times"]))
	if err != nil || times < 1 {
		return fmt.Errorf("循环次数必须是正整数，实际 %q", st.Args["times"])
	}
	if times > 1000 {
		return errors.New("循环次数上限 1000")
	}

	*loopSeq++
	key := fmt.Sprintf("job:%s:loop:%d", jobName, *loopSeq)
	esc := escapeLuaString(key)

	// 计数器置零
	*out = append(*out, model.JobStep{
		Des: st.Des,
		Script: fmt.Sprintf(`ctx.set("%s", "0")
return resp.ok()`, esc),
	})

	// 判断：到次数就跳末尾
	checkIdx := len(*out)
	*out = append(*out, model.JobStep{Des: st.Des, Action: ActionLoop})

	if err := compileList(out, st.Children, jobName, loopSeq, depth+1); err != nil {
		return err
	}

	// 计数 +1 并回跳
	*out = append(*out, model.JobStep{
		Des: st.Des,
		Script: fmt.Sprintf(`local t = ctx.get("%s")
local c = tonumber(t.has and t.value or "0") or 0
ctx.set("%s", tostring(c + 1))
return resp.go(%d)`, esc, esc, checkIdx),
	})

	endIdx := len(*out)
	(*out)[checkIdx].Script = fmt.Sprintf(`local t = ctx.get("%s")
local c = tonumber(t.has and t.value or "0") or 0
if c >= %d then return resp.go(%d) end
return resp.ok()`, esc, times, endIdx)
	return nil
}

var _ = json.Marshal

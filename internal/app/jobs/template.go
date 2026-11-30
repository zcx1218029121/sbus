package jobs

import (
	"fmt"
	"strconv"
	"strings"
)

// TemplateField 一个动作的参数。
type TemplateField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"` // text | int | float
	Required bool     `json:"required"`
	Default  string   `json:"default,omitempty"`
	Hint     string   `json:"hint,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// StepTemplate 一个"动作"：低手模式下用户只选动作、填表单。
//
// Template 里的 {key} 占位符由 Render 替换成对应的 Lua 字面量；
// 字符串字段会被转义后放进引号内，数值字段则原样作为数字。
type StepTemplate struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Fields      []TemplateField `json:"fields"`
	Template    string          `json:"template"`
	// Nested 嵌套能力："" 无 / "children" 只有子步骤 / "both" 子步骤 + 否则分支
	Nested string `json:"nested,omitempty"`
}

// StepTemplates 动作目录。与 Lua 侧 ctx / resp 的能力一一对应。
func StepTemplates() []StepTemplate {
	return []StepTemplate{
		{
			ID:          "write",
			Name:        "写入点位",
			Description: "向指定设备的点位写入一个数值，失败则该步骤失败。",
			Fields: []TemplateField{
				{Key: "model", Label: "模型 ID", Type: "text", Required: true, Hint: "如 3"},
				{Key: "point", Label: "点位 ID", Type: "text", Required: true, Hint: "如 SOC"},
				{Key: "value", Label: "写入值", Type: "float", Required: true, Hint: "数字，如 1"},
			},
			Template: `local r = ctx.write("{model}", "{point}", {value})
if r ~= 0 then
  return resp.fail("写入 {model}.{point} 失败，代码 " .. tostring(r))
end
return resp.ok()`,
		},
		{
			ID:          "read",
			Name:        "读取点位",
			Description: "把某个点位的当前值读进流程变量，供后面的条件判断使用。",
			Fields: []TemplateField{
				{Key: "model", Label: "模型 ID", Type: "text", Required: true},
				{Key: "point", Label: "点位 ID", Type: "text", Required: true},
				{Key: "field", Label: "取哪个值", Type: "select", Required: true, Default: "value",
					Options: []string{"value", "strValue"},
					Hint:    "value 数值 / strValue 原始字符串"},
				{Key: "variable", Label: "存入变量", Type: "text", Required: true, Hint: "后面用条件判断比较它"},
			},
			Template: `local m = ctx.getModel("{model}")
local p = (m.points ~= nil) and m.points["{point}"] or nil
if p == nil then
  return resp.fail("读取 {model}.{point} 失败：模型或点位不存在")
end
ctx.set("{variable}", tostring(p.{field}))
return resp.ok()`,
		},
		{
			ID:          "check",
			Name:        "等待点位到达",
			Description: "轮询等待某个点位的值等于期望值，超时则步骤失败。",
			Fields: []TemplateField{
				{Key: "model", Label: "模型 ID", Type: "text", Required: true},
				{Key: "point", Label: "点位 ID", Type: "text", Required: true},
				{Key: "expect", Label: "期望值", Type: "float", Required: true},
				{Key: "interval", Label: "轮询间隔(ms)", Type: "int", Required: true, Default: "500"},
				{Key: "timeout", Label: "超时(秒)", Type: "int", Required: true, Default: "60"},
			},
			Template: `local r = ctx.check("{model}", "{point}", {expect}, {interval}, {timeout})
if r ~= 0 then
  return resp.fail("等待 {model}.{point} 到达 {expect} 失败，代码 " .. tostring(r))
end
return resp.ok()`,
		},
		{
			ID:          "report",
			Name:        "上报",
			Description: "立即把当前数据上报到北向通道。放在定时任务里就是定时上报。",
			Fields: []TemplateField{
				{Key: "mode", Label: "上报内容", Type: "select", Required: true, Default: "all",
					Options: []string{"all", "changed"},
					Hint:    "all 全量 / changed 自上次以来有变化的点"},
				{Key: "models", Label: "限定模型", Type: "text",
					Hint: "仅 all 模式有效，逗号分隔；留空表示全部"},
			},
			Template: `local ok, err = ctx.report("{mode}", "{models}")
if err == nil and ok == nil then
  return resp.fail("上报失败: " .. tostring(err))
end
return resp.ok()`,
		},
		{
			ID:          "wait",
			Name:        "等待一段时间",
			Description: "原地等待指定毫秒数后继续。",
			Fields: []TemplateField{
				{Key: "ms", Label: "等待(毫秒)", Type: "int", Required: true, Default: "1000"},
			},
			Template: `ctx.wait({ms})
return resp.ok()`,
		},
		{
			ID:          "set",
			Name:        "设置流程变量",
			Description: "把键值写进流程参数，后续步骤可用 ctx.get 读取。",
			Fields: []TemplateField{
				{Key: "key", Label: "变量名", Type: "text", Required: true},
				{Key: "value", Label: "变量值", Type: "text", Required: true},
			},
			Template: `ctx.set("{key}", "{value}")
return resp.ok()`,
		},
		{
			ID:          "fail",
			Name:        "主动失败",
			Description: "立即让这一步失败并给出原因（后续按重试策略处理）。",
			Fields: []TemplateField{
				{Key: "msg", Label: "失败原因", Type: "text", Required: true, Default: "人工中止"},
			},
			Template: `return resp.fail("{msg}")`,
		},
		{
			ID:          "go",
			Name:        "跳转到指定步骤",
			Description: "跳到第 N 步继续执行（从 0 开始编号）。",
			Fields: []TemplateField{
				{Key: "stage", Label: "目标步骤号", Type: "int", Required: true, Default: "0"},
			},
			Template: `return resp.go({stage})`,
		},
		{
			ID:          "if",
			Name:        "条件判断",
			Description: "比较一个流程变量；成立走「则」分支，否则走「否则」分支。",
			Nested:      "both",
			Fields: []TemplateField{
				{Key: "key", Label: "变量名", Type: "text", Required: true},
				{
					Key: "op", Label: "比较方式", Type: "select", Required: true, Default: "eq",
					Options: []string{"eq", "neq", "gt", "ge", "lt", "le"},
					Hint:    "eq 等于 / neq 不等于 / gt 大于 / ge 大于等于 / lt 小于 / le 小于等于",
				},
				{Key: "value", Label: "比较值", Type: "text", Required: true},
			},
		},
		{
			ID:          "loop",
			Name:        "循环",
			Description: "把「循环体」重复执行指定次数。",
			Nested:      "children",
			Fields: []TemplateField{
				{Key: "times", Label: "循环次数", Type: "int", Required: true, Default: "3", Hint: "1-1000"},
			},
		},
		{
			ID:          "script",
			Name:        "自定义脚本（高手）",
			Description: "直接编写 Lua。低手模式用不到，留作逃生口。",
			Fields:      nil,
			Template:    "",
		},
	}
}

// TemplateOf 按动作 ID 取模板。
func TemplateOf(id string) (StepTemplate, bool) {
	for _, t := range StepTemplates() {
		if t.ID == id {
			return t, true
		}
	}
	return StepTemplate{}, false
}

// Render 用参数渲染出 Lua 脚本。
//
// 字符串字段按 Lua 字符串字面量转义；数值字段必须是合法数字，
// 否则报错而不是生成一个跑不通的脚本。
func Render(action string, args map[string]string) (string, error) {
	if action == "" || action == "script" {
		return "", nil
	}
	tpl, ok := TemplateOf(action)
	if !ok {
		return "", fmt.Errorf("未知动作 %q", action)
	}

	out := tpl.Template
	for _, f := range tpl.Fields {
		raw := strings.TrimSpace(args[f.Key])

		if f.Required && raw == "" && f.Default == "" {
			return "", fmt.Errorf("动作「%s」缺少参数 %s", tpl.Name, f.Label)
		}
		if raw == "" {
			raw = f.Default
		}

		var lit string
		switch f.Type {
		case "int":
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return "", fmt.Errorf("动作「%s」的参数 %s 必须是整数，实际 %q", tpl.Name, f.Label, raw)
			}
			lit = strconv.FormatInt(n, 10)
		case "float":
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return "", fmt.Errorf("动作「%s」的参数 %s 必须是数字，实际 %q", tpl.Name, f.Label, raw)
			}
			lit = strconv.FormatFloat(v, 'f', -1, 64)
		case "select":
			// select 的值会直接拼进代码（不加引号），必须限定在允许集合内
			allowed := false
			for _, o := range f.Options {
				if o == raw {
					allowed = true
					break
				}
			}
			if !allowed {
				return "", fmt.Errorf("动作「%s」的参数 %s 取值 %q 不在允许范围", tpl.Name, f.Label, raw)
			}
			lit = raw
		default:
			// 字符串：转义后仍放在模板已有的引号内
			lit = escapeLuaString(raw)
		}

		out = strings.ReplaceAll(out, "{"+f.Key+"}", lit)
	}
	return out, nil
}

// escapeLuaString 转义要放进双引号里的内容。
func escapeLuaString(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
	)
	return r.Replace(s)
}

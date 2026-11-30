package vm_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"trcb"
	"trcb/internal/vm"
	"trcb/model"
)

// fakeHost 证明改造的核心收益：脚本执行不再需要真设备、真库、真 broker。
//
// 改造前这是不可能的 —— internal/vm 直接引用 global.* 共 36 处，
// 想跑一个脚本就得先把整个进程的环境搭起来。
// reportCall 一次脚本触发的上报。
type reportCall struct {
	mode   string
	models []string
}

// runCall 一次脚本触发的任务。
type runCall struct {
	name   string
	params map[string]any
}

type fakeHost struct {
	jobs       []runCall
	reports    []reportCall
	appReports []string
	luaPath    string
	deviceID   string
	models     map[string]*trcb.Model
	params     map[string]*model.Param
	published  []string
}

func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()
	p, err := filepath.Abs("../../lua") // 仓库里的 lua/ 目录（resp.lua、json.lua 在这）
	if err != nil {
		t.Fatalf("解析 lua 路径: %v", err)
	}
	return &fakeHost{
		// 与 initialize/execution.go 里的 global.LUA_PATH 格式保持一致：
		// 这是一整条 Lua 语句，不是目录
		luaPath:  fmt.Sprintf("package.path = '%s/' .. [[/?.lua]] ", p),
		deviceID: "20000001",
		models: map[string]*trcb.Model{
			"m1": {
				ID:   "m1",
				Name: "测试模型",
				Points: []trcb.Point{
					{ID: "p1", Name: "SOC", Des: "电量", Value: 42, Type: trcb.Uint16},
				},
			},
		},
		params: map[string]*model.Param{},
	}
}

func (h *fakeHost) LuaPath() string  { return h.luaPath }
func (h *fakeHost) DeviceID() string { return h.deviceID }

func (h *fakeHost) Model(id string) (*trcb.Model, bool) {
	m, ok := h.models[id]
	return m, ok
}

func (h *fakeHost) AllModels() []*trcb.Model {
	out := make([]*trcb.Model, 0, len(h.models))
	for _, m := range h.models {
		out = append(out, m)
	}
	return out
}

func (h *fakeHost) Device(id string) (trcb.DeviceModel, bool) { return nil, false }

func (h *fakeHost) Publish(topic string, qos byte, retained bool, payload any) error {
	h.published = append(h.published, topic)
	return nil
}

func (h *fakeHost) UpstreamModel(id string) (*trcb.Model, bool) { return nil, false }

func (h *fakeHost) Param(key string) (*model.Param, error) {
	p, ok := h.params[key]
	if !ok {
		return nil, vm.ErrNotFound
	}
	return p, nil
}

func (h *fakeHost) InsertParam(p *model.Param) error { h.params[p.Key] = p; return nil }
func (h *fakeHost) SaveParam(p *model.Param) error   { h.params[p.Key] = p; return nil }
func (h *fakeHost) DeleteParam(key string) error     { delete(h.params, key); return nil }

// ReportApp 记录按通道上报。
func (h *fakeHost) ReportApp(name string) error {
	h.appReports = append(h.appReports, name)
	return nil
}

// Report 记录脚本触发的上报。
func (h *fakeHost) Report(mode string, models []string) error {
	h.reports = append(h.reports, reportCall{mode: mode, models: models})
	return nil
}

// RunJob 记录脚本触发的任务，供用例断言。
func (h *fakeHost) RunJob(name string, params map[string]any) (string, error) {
	h.jobs = append(h.jobs, runCall{name: name, params: params})
	return "seq-" + name, nil
}

func (h *fakeHost) ActiveBranches() []*model.MainBranch    { return nil }
func (h *fakeHost) SetBranchMod(seq string, mod int) error { return nil }
func (h *fakeHost) ResetBarrier()                          {}

func (h *fakeHost) RootUser() (*model.User, error) { return nil, errors.New("无用户") }
func (h *fakeHost) UserByName(name string) (*model.User, error) {
	return nil, errors.New("无用户")
}
func (h *fakeHost) SaveUser(u *model.User) error                           { return nil }
func (h *fakeHost) UpdateUserStruct(u *model.User) error                   { return nil }
func (h *fakeHost) UpdateUserFields(u *model.User, f map[string]any) error { return nil }

// TestScriptRunsWithoutInfrastructure 验证：注入 fake host 后，
// 一段读模型、写参数、返回结果的脚本可以完整跑通。
func TestScriptRunsWithoutInfrastructure(t *testing.T) {
	h := newFakeHost(t)
	vm.SetHost(h)

	script := `
local m = ctx.getModel("m1")
local v = 0
if m.points then
    for _, p in pairs(m.points) do
        if p.name == "SOC" then v = p.value end
    end
end
ctx.set("lastSoc", "42")
return resp.okWithData({soc = v})
`
	fun := vm.NewFun(script, "", nil)
	got, err := fun.Do()
	if err != nil {
		t.Fatalf("脚本执行失败: %v", err)
	}

	// 走通了 getModel -> Lua -> resp.okWithData
	if soc, ok := got["soc"].(float64); !ok || soc != 42 {
		t.Fatalf("soc = %v, 期望 42", got["soc"])
	}
	if status, ok := got["status"].(float64); !ok || status != 0 {
		t.Fatalf("status = %v, 期望 0", got["status"])
	}

	// 走通了 set -> host.Param 写入
	if p, ok := h.params["lastSoc"]; !ok || p.Value != "42" {
		t.Fatalf("参数未写入: %+v", h.params)
	}
}

// TestScriptMissingParam 验证 ErrNotFound 语义被保留：
// get 不存在的 key 时返回 has=false，而不是报错。
func TestScriptMissingParam(t *testing.T) {
	h := newFakeHost(t)
	vm.SetHost(h)

	script := `
local r = ctx.get("not-exist")
if r.has then
    return resp.okWithData({has = 1})
end
return resp.fail("missing")
`
	got, err := vm.NewFun(script, "", nil).Do()
	if err != nil {
		t.Fatalf("脚本执行失败: %v", err)
	}
	if status, ok := got["status"].(float64); !ok || status != 7 {
		t.Fatalf("status = %v, 期望 7（fail）", got["status"])
	}
}

// TestPublishGoesThroughHost 验证北向出口走 Host，不再直连 GVA_CLI。
func TestPublishGoesThroughHost(t *testing.T) {
	h := newFakeHost(t)
	vm.SetHost(h)

	script := `ctx.publish("/trcb/get/1", 1, false, "hello") return resp.ok()`
	if _, err := vm.NewFun(script, "", nil).Do(); err != nil {
		t.Fatalf("脚本执行失败: %v", err)
	}
	if len(h.published) != 1 || h.published[0] != "/trcb/get/1" {
		t.Fatalf("publish 未经过 host: %v", h.published)
	}
}

// TestScriptCallsJobWithObjectParams 脚本可以按名字触发任务，入参是对象。
//
// 这是"协议帧 → 可编排控制"的关键：适配脚本只把帧翻译成一次控制意图，
// 真正的控制序列留在任务定义里。
func TestScriptCallsJobWithObjectParams(t *testing.T) {
	h := newFakeHost(t)
	vm.SetHost(h)

	script := `
local seq, err = ctx.runJob("夜间巡检", { cabinet = 3, reason = "远端遥调" })
if err ~= nil then
    return resp.fail("触发失败: " .. err)
end
return resp.okWithData({seq = seq})
`
	fun := vm.NewFun(script, "", nil)
	got, err := fun.Do()
	if err != nil {
		t.Fatalf("脚本执行失败: %v", err)
	}

	if len(h.jobs) != 1 {
		t.Fatalf("应触发 1 次任务，实际 %d", len(h.jobs))
	}
	call := h.jobs[0]
	if call.name != "夜间巡检" {
		t.Fatalf("任务名 = %q", call.name)
	}
	if call.params["cabinet"] != 3.0 {
		t.Fatalf("对象入参没传进去: %v", call.params)
	}
	if call.params["reason"] != "远端遥调" {
		t.Fatalf("字符串入参没传进去: %v", call.params)
	}

	if seq, ok := got["seq"].(string); !ok || seq != "seq-夜间巡检" {
		t.Fatalf("Seq 应回传给脚本: %v", got["seq"])
	}
}

// TestScriptReadsDecodedParams req.main 是解码后的对象，不用自己 json.decode。
func TestScriptReadsDecodedParams(t *testing.T) {
	h := newFakeHost(t)
	vm.SetHost(h)

	fun := vm.NewFun(`
if req.main == nil then return resp.fail("req.main 不存在") end
return resp.okWithData({ cabinet = req.main.cabinet, mode = req.main.mode })
`, "", map[string]string{"mainParms": `{"cabinet":7,"mode":"auto"}`})

	got, err := fun.Do()
	if err != nil {
		t.Fatalf("脚本执行失败: %v", err)
	}
	if got["cabinet"] != 7.0 || got["mode"] != "auto" {
		t.Fatalf("解码入参不对: %v", got)
	}
}

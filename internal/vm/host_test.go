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
type fakeHost struct {
	luaPath   string
	deviceID  string
	models    map[string]*trcb.Model
	params    map[string]*model.Param
	published []string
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

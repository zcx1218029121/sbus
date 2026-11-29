package configsvc_test

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"trcb"
	"trcb/conf"
	cfgsvc "trcb/internal/adapter/store/config"
	"trcb/internal/app/configsvc"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

// fakeApplier 记录热应用调用，不碰真实运行时。
type fakeApplier struct {
	applied  []string
	removed  []string
	channels []appliedChannel
}

type appliedChannel struct {
	id     string
	models []string
}

func (f *fakeApplier) ApplyChannel(id string, ch conf.Device, models []trcb.Model) bool {
	ids := make([]string, 0, len(models))
	for _, m := range models {
		ids = append(ids, m.ID)
	}
	f.channels = append(f.channels, appliedChannel{id: id, models: ids})
	return true
}

func (f *fakeApplier) Apply(m trcb.Model) bool {
	f.applied = append(f.applied, m.ID)
	return true
}

func (f *fakeApplier) Remove(id string) bool {
	f.removed = append(f.removed, id)
	return true
}

func newService(t *testing.T) (*configsvc.Service, *cfgsvc.Store, *fakeApplier) {
	t.Helper()

	dsn := fmt.Sprintf("file:svc_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: glogger.Default.LogMode(glogger.Silent),
	})
	if err != nil {
		t.Fatalf("打开内存库: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	store, err := cfgsvc.Open(db)
	if err != nil {
		t.Fatalf("建表: %v", err)
	}
	// 预置一个通道，供模型引用
	if _, err := store.Seed(&conf.Config{
		Devices: map[string]conf.Device{
			"1": {P: "modbus", Rtu: conf.Rtu{Name: "/dev/ttyS0", Baud: 9600}},
		},
	}); err != nil {
		t.Fatalf("播种通道: %v", err)
	}

	ap := &fakeApplier{}
	svc := configsvc.New(store, ap)
	// 测试二进制没有 import 驱动，手动声明可用协议
	svc.HasProtocol = func(p string) bool { return p == "modbus" || p == "645" }
	return svc, store, ap
}

// TestSaveValidModelPersistsAndApplies 正常路径：校验通过 -> 落库 -> 热应用。
func TestSaveValidModelPersistsAndApplies(t *testing.T) {
	svc, _, ap := newService(t)

	m := trcb.Model{
		ID: "m1", Device: "1", Name: "测试",
		Points: []trcb.Point{
			{ID: "p1", Name: "电压", Address: "1!400001!B!16"},
			{ID: "p2", Name: "计算点", Ca: "return dm['p1'] * 2"},
		},
	}

	rep, err := svc.Save(m)
	if err != nil {
		t.Fatalf("保存: %v", err)
	}
	if rep.Errors != 0 {
		t.Fatalf("合法配置不应报错: %+v", rep.Issues)
	}

	got, err := svc.Get("m1")
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if got.Name != "测试" || len(got.Points) != 2 {
		t.Fatalf("落库内容不对: %+v", got)
	}

	if len(ap.applied) != 1 || ap.applied[0] != "m1" {
		t.Fatalf("应热应用一次 m1, 实际 %v", ap.applied)
	}
}

// TestSaveRejectsDuplicatePointID 校验失败必须**不落库、不热应用**。
// 这是"坏配置连库都进不去"的核心保证。
func TestSaveRejectsDuplicatePointID(t *testing.T) {
	svc, _, ap := newService(t)

	m := trcb.Model{
		ID: "m1", Device: "1",
		Points: []trcb.Point{
			{ID: "dup", Name: "a", Address: "1!400001!B!16"},
			{ID: "dup", Name: "b", Address: "1!400002!B!16"},
		},
	}

	rep, err := svc.Save(m)
	if err != nil {
		t.Fatalf("保存不应返回系统错误: %v", err)
	}
	if rep.Errors == 0 {
		t.Fatal("重复点位 ID 应被拦下")
	}
	if rep.Issues[0].Code != "PT002" {
		t.Fatalf("错误码 = %s, 期望 PT002", rep.Issues[0].Code)
	}

	// 关键断言：库没被写
	if _, err := svc.Get("m1"); !errors.Is(err, configsvc.ErrNotFound) {
		t.Fatalf("坏配置不应落库, 实际读到: %v", err)
	}
	if len(ap.applied) != 0 {
		t.Fatalf("坏配置不应热应用, 实际 %v", ap.applied)
	}
}

// TestSaveRejectsMissingChannel 模型引用了不存在的通道。
func TestSaveRejectsMissingChannel(t *testing.T) {
	svc, _, _ := newService(t)

	rep, err := svc.Save(trcb.Model{
		ID: "m1", Device: "does-not-exist",
		Points: []trcb.Point{{ID: "p1", Address: "1!400001!B!16"}},
	})
	if err != nil {
		t.Fatalf("保存: %v", err)
	}
	if rep.Errors == 0 {
		t.Fatal("缺失通道应被拦下")
	}
	if rep.Issues[0].Code != "MODEL002" {
		t.Fatalf("错误码 = %s, 期望 MODEL002", rep.Issues[0].Code)
	}
}

// TestSaveRejectsPointWithoutAddressOrCa 永远产生不了值的点位。
func TestSaveRejectsPointWithoutAddressOrCa(t *testing.T) {
	svc, _, _ := newService(t)

	rep, _ := svc.Save(trcb.Model{
		ID: "m1", Device: "1",
		Points: []trcb.Point{{ID: "dead", Name: "死点位"}},
	})
	if rep.Errors == 0 {
		t.Fatal("既无地址也无 Ca 的点位应被拦下")
	}
}

// TestValidateDoesNotPersist 预检接口不能有副作用。
func TestValidateDoesNotPersist(t *testing.T) {
	svc, _, ap := newService(t)

	m := trcb.Model{
		ID: "m1", Device: "1",
		Points: []trcb.Point{{ID: "p1", Address: "1!400001!B!16"}},
	}
	rep, err := svc.Validate(m)
	if err != nil {
		t.Fatalf("预检: %v", err)
	}
	if rep.Errors != 0 {
		t.Fatalf("应通过: %+v", rep.Issues)
	}

	if _, err := svc.Get("m1"); !errors.Is(err, configsvc.ErrNotFound) {
		t.Fatal("预检不应落库")
	}
	if len(ap.applied) != 0 {
		t.Fatal("预检不应热应用")
	}
}

// TestDeleteStopsAndRemoves 删除要同时清库和停任务。
func TestDeleteStopsAndRemoves(t *testing.T) {
	svc, _, ap := newService(t)

	if _, err := svc.Save(trcb.Model{
		ID: "m1", Device: "1",
		Points: []trcb.Point{{ID: "p1", Address: "1!400001!B!16"}},
	}); err != nil {
		t.Fatalf("保存: %v", err)
	}

	if err := svc.Delete("m1"); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if _, err := svc.Get("m1"); !errors.Is(err, configsvc.ErrNotFound) {
		t.Fatal("删除后仍能读到")
	}
	if len(ap.removed) != 1 || ap.removed[0] != "m1" {
		t.Fatalf("应停止一次 m1, 实际 %v", ap.removed)
	}
}

// TestListSorted 列表按 ID 排序，前端表格才有稳定顺序。
func TestListSorted(t *testing.T) {
	svc, _, _ := newService(t)

	for _, id := range []string{"m-c", "m-a", "m-b"} {
		if _, err := svc.Save(trcb.Model{
			ID: id, Device: "1",
			Points: []trcb.Point{{ID: "p-" + id, Address: "1!400001!B!16"}},
		}); err != nil {
			t.Fatalf("保存 %s: %v", id, err)
		}
	}

	list, err := svc.List()
	if err != nil {
		t.Fatalf("列表: %v", err)
	}
	want := []string{"m-a", "m-b", "m-c"}
	if len(list) != len(want) {
		t.Fatalf("数量 = %d", len(list))
	}
	for i, w := range want {
		if list[i].ID != w {
			t.Fatalf("第 %d 个 = %s, 期望 %s", i, list[i].ID, w)
		}
	}
}

// ---- 通道 ----

// TestSaveChannelRejectsUnknownProtocol 协议未注册 -> 建不起设备。
func TestSaveChannelRejectsUnknownProtocol(t *testing.T) {
	svc, _, ap := newService(t)

	rep, err := svc.SaveChannel("9", conf.Device{
		P:   "iec61850",
		Rtu: conf.Rtu{Name: "/dev/ttyS9"},
	})
	if err != nil {
		t.Fatalf("保存: %v", err)
	}
	if rep.Errors == 0 || rep.Issues[0].Code != "CHN001" {
		t.Fatalf("应报 CHN001, 实际 %+v", rep.Issues)
	}
	if len(ap.channels) != 0 {
		t.Fatal("校验失败不应热应用")
	}
}

// TestSaveChannelRejectsNoEndpoint 既无串口名也无 tcp 地址。
func TestSaveChannelRejectsNoEndpoint(t *testing.T) {
	svc, _, _ := newService(t)

	rep, _ := svc.SaveChannel("9", conf.Device{P: "modbus"})
	if rep.Errors == 0 || rep.Issues[0].Code != "CHN002" {
		t.Fatalf("应报 CHN002, 实际 %+v", rep.Issues)
	}
}

// TestSaveChannelAppliesBoundModels 改通道要连带重建该通道上的模型。
func TestSaveChannelAppliesBoundModels(t *testing.T) {
	svc, _, ap := newService(t)

	// 通道 1 上挂两个模型
	for _, id := range []string{"m1", "m2"} {
		if _, err := svc.Save(trcb.Model{
			ID: id, Device: "1",
			Points: []trcb.Point{{ID: "p-" + id, Address: "1!400001!B!16"}},
		}); err != nil {
			t.Fatalf("保存模型 %s: %v", id, err)
		}
	}

	rep, err := svc.SaveChannel("1", conf.Device{
		P:   "modbus",
		Rtu: conf.Rtu{Name: "/dev/ttyS0", Baud: 19200, Parity: "E"},
	})
	if err != nil {
		t.Fatalf("保存通道: %v", err)
	}
	if rep.Errors != 0 {
		t.Fatalf("应通过校验: %+v", rep.Issues)
	}

	if len(ap.channels) != 1 {
		t.Fatalf("应热应用 1 次, 实际 %d", len(ap.channels))
	}
	got := ap.channels[0]
	if got.id != "1" {
		t.Fatalf("通道 ID = %s", got.id)
	}
	// 不依赖返回顺序：只要两个模型都带上即可
	sort.Strings(got.models)
	if len(got.models) != 2 || got.models[0] != "m1" || got.models[1] != "m2" {
		t.Fatalf("应带上该通道的 2 个模型, 实际 %v", got.models)
	}
}

// TestDeleteChannelRefusedWhenReferenced 仍有模型引用时拒绝删除。
func TestDeleteChannelRefusedWhenReferenced(t *testing.T) {
	svc, store, _ := newService(t)

	if _, err := svc.Save(trcb.Model{
		ID: "m1", Device: "1",
		Points: []trcb.Point{{ID: "p1", Address: "1!400001!B!16"}},
	}); err != nil {
		t.Fatalf("保存模型: %v", err)
	}

	err := svc.DeleteChannel("1")
	if err == nil {
		t.Fatal("被引用的通道不应允许删除")
	}
	if !strings.Contains(err.Error(), "仍被") {
		t.Fatalf("错误信息应说明被引用: %v", err)
	}

	// 通道仍在库里
	if _, err := store.GetChannel("1"); err != nil {
		t.Fatalf("通道不应被删除: %v", err)
	}
}

// TestDeleteChannelWhenUnused 无引用时可以删除。
func TestDeleteChannelWhenUnused(t *testing.T) {
	svc, store, _ := newService(t)

	if err := svc.DeleteChannel("1"); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if _, err := store.GetChannel("1"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("通道应已删除: %v", err)
	}
}

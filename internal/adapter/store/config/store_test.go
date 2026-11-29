package config_test

import (
	"fmt"
	"os"
	"reflect"
	"sort"
	"testing"
	"time"

	"trcb"
	"trcb/conf"
	cfgsvc "trcb/internal/adapter/store/config"

	"github.com/glebarez/sqlite"
	"github.com/spf13/viper"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

func openStore(t *testing.T) *cfgsvc.Store {
	t.Helper()
	dsn := fmt.Sprintf("file:cfg_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: glogger.Default.LogMode(glogger.Silent),
	})
	if err != nil {
		t.Fatalf("打开内存库: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("取连接: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)

	s, err := cfgsvc.Open(db)
	if err != nil {
		t.Fatalf("建表: %v", err)
	}
	return s
}

func sampleConfig() *conf.Config {
	return &conf.Config{
		Devices: map[string]conf.Device{
			"1": {P: "modbus", Rtu: conf.Rtu{Name: "/dev/ttyS7", Baud: 9600, Parity: "N"}},
			"2": {P: "modbus-tcp", Address: "192.168.1.10:502", Delay: 200, TimeOut: 5},
			"3": {
				P:     "645",
				Rtu:   conf.Rtu{Name: "/dev/ttyS4", Baud: 2400, Size: 8, Parity: "E", StopBits: 1},
				Delay: 100, TimeOut: 3,
			},
		},
		Model: map[string]trcb.Model{
			"m-battery": {
				Device: "1",
				Name:   "电池仓",
				Meta:   map[string]string{"model": "gs330", "name": "电池1-5"},
				Points: []trcb.Point{
					{
						ID: "1#SOC", Name: "SOC", Des: "电量", Symbol: "SOC",
						Address: "1!400152!B!16", Type: trcb.Uint16, Rate: 1,
						Act: trcb.CanReadWrite, Meta: map[string]string{"g": "单仓数据1", "type": "battery"},
					},
					{
						ID: "1#power", Name: "power", Des: "功率", Symbol: "KW",
						Type: trcb.Float32, Rate: 1, Ca: "return dm['1#SOC'] / 100",
						Meta: map[string]string{"g": "单仓数据1", "type": "battery"},
					},
					{
						ID: "1#ID", Name: "ID", Des: "电池编号", Address: "1!400291!B!16",
						Type: trcb.Str, Rate: 1, Must: false, Er: true,
						Meta: map[string]string{"g": "单仓数据1", "type": "battery", "sLen": "16"},
					},
				},
			},
			"m-meter": {
				Device:       "3",
				Name:         "640表计",
				Interval:     500,
				EnableReport: true,
				Points: []trcb.Point{
					{
						ID: "09#UA", Name: "UA", Address: "9!040F0102", Type: trcb.Float32,
						Rate: 0.01, Max: 300, Min: 0, Step: 10, Default: 220, Per: "return true",
						Meta: map[string]string{"type": "meterData"},
					},
				},
			},
		},
	}
}

// normalize 让 TOML 解析结果与写入库后的形态可比：
// 模型 ID 在全量配置里来自 map 键，写出时才有。
func normalize(cfg *conf.Config) {
	for id, m := range cfg.Model {
		m.ID = id
		cfg.Model[id] = m
	}
}

// TestSeedAndRoundTrip 核心保证：TOML -> DB -> 结构体 的首尾一致。
// 只要这条成立，切换权威源就不会改变任何运行时行为。
func TestSeedAndRoundTrip(t *testing.T) {
	s := openStore(t)
	cfg := sampleConfig()

	rep, err := s.Seed(cfg)
	if err != nil {
		t.Fatalf("播种: %v", err)
	}
	if !rep.Seeded {
		t.Fatal("首次应执行播种")
	}
	if len(rep.DuplicatePoints) != 0 {
		t.Fatalf("示例配置不应有重复点位: %v", rep.DuplicatePoints)
	}

	gotChannels, err := s.Channels()
	if err != nil {
		t.Fatalf("读通道: %v", err)
	}
	if !reflect.DeepEqual(cfg.Devices, gotChannels) {
		t.Fatalf("通道往返不一致\n期望: %#v\n实际: %#v", cfg.Devices, gotChannels)
	}

	normalize(cfg)
	gotModels, err := s.Models()
	if err != nil {
		t.Fatalf("读物模型: %v", err)
	}
	if !reflect.DeepEqual(cfg.Model, gotModels) {
		for id, want := range cfg.Model {
			got, ok := gotModels[id]
			if !ok {
				t.Fatalf("模型 %s 丢失", id)
			}
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("模型 %s 往返不一致\n期望: %#v\n实际: %#v", id, want, got)
			}
		}
		t.Fatal("模型集合不一致")
	}
}

// TestSeedIsIdempotent 重复启动不应重复播种。
func TestSeedIsIdempotent(t *testing.T) {
	s := openStore(t)
	cfg := sampleConfig()

	if _, err := s.Seed(cfg); err != nil {
		t.Fatalf("首次播种: %v", err)
	}
	rep, err := s.Seed(cfg)
	if err != nil {
		t.Fatalf("二次播种: %v", err)
	}
	if rep.Seeded {
		t.Fatal("二次播种应被跳过")
	}

	c, m, p, err := s.Stats()
	if err != nil {
		t.Fatalf("统计: %v", err)
	}
	if c != 3 || m != 2 || p != 4 {
		t.Fatalf("规模 = %d通道/%d模型/%d点位, 期望 3/2/4", c, m, p)
	}
}

// TestSeedEmptyConfig 空配置不应把库标记为已播种。
func TestSeedEmptyConfig(t *testing.T) {
	s := openStore(t)

	rep, err := s.Seed(&conf.Config{})
	if err != nil {
		t.Fatalf("播种: %v", err)
	}
	if rep.Seeded {
		t.Fatal("空配置不应播种")
	}
	done, err := s.Seeded()
	if err != nil {
		t.Fatalf("查询播种状态: %v", err)
	}
	if done {
		t.Fatal("空配置不应标记为已播种")
	}
}

// TestPointOrderPreserved 点位顺序必须与配置一致（采集顺序依赖它）。
func TestPointOrderPreserved(t *testing.T) {
	s := openStore(t)
	cfg := sampleConfig()
	if _, err := s.Seed(cfg); err != nil {
		t.Fatalf("播种: %v", err)
	}

	models, err := s.Models()
	if err != nil {
		t.Fatalf("读模型: %v", err)
	}
	want := cfg.Model["m-battery"].Points
	got := models["m-battery"].Points
	if len(got) != len(want) {
		t.Fatalf("点位数 = %d, 期望 %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID {
			t.Fatalf("第 %d 个点位 = %s, 期望 %s（顺序被打乱）", i, got[i].ID, want[i].ID)
		}
	}
}

// TestRoundTripRealConfig 用仓库里真实的 config.toml 做往返验证。
// 文件不存在时跳过；存在时这是一条强保证：迁移不会改变任何配置语义。
func TestRoundTripRealConfig(t *testing.T) {
	path := "../../../../config.toml"
	if _, err := os.Stat(path); err != nil {
		t.Skip("仓库中没有 config.toml")
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("toml")
	if err := v.ReadInConfig(); err != nil {
		t.Fatalf("解析 config.toml: %v", err)
	}
	var cfg conf.Config
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatalf("反序列化: %v", err)
	}

	s := openStore(t)
	rep, err := s.Seed(&cfg)
	if err != nil {
		t.Fatalf("播种: %v", err)
	}
	if !rep.Seeded {
		t.Fatal("真实配置应完成播种")
	}
	// 播种不应因重复点位而失败，但必须如实报告。
	// 这里不写死具体配置内容：独立统计一遍，和报告对账。
	want := countDuplicates(cfg.Model)
	if len(rep.DuplicatePoints) != want {
		t.Fatalf("重复点位报告 %d 个, 期望 %d: %v", len(rep.DuplicatePoints), want, rep.DuplicatePoints)
	}

	gotChannels, err := s.Channels()
	if err != nil {
		t.Fatalf("读通道: %v", err)
	}
	if !reflect.DeepEqual(cfg.Devices, gotChannels) {
		t.Fatal("真实配置的通道往返不一致")
	}

	normalize(&cfg)
	gotModels, err := s.Models()
	if err != nil {
		t.Fatalf("读模型: %v", err)
	}
	if len(gotModels) != len(cfg.Model) {
		t.Fatalf("模型数 = %d, 期望 %d", len(gotModels), len(cfg.Model))
	}
	for id, want := range cfg.Model {
		got, ok := gotModels[id]
		if !ok {
			t.Fatalf("模型 %s 丢失", id)
		}
		if len(got.Points) != len(want.Points) {
			t.Fatalf("模型 %s 点位数 = %d, 期望 %d", id, len(got.Points), len(want.Points))
		}
		if !reflect.DeepEqual(want, got) {
			for i := range want.Points {
				if !reflect.DeepEqual(want.Points[i], got.Points[i]) {
					t.Fatalf("模型 %s 第 %d 个点位往返不一致\n期望: %#v\n实际: %#v",
						id, i, want.Points[i], got.Points[i])
				}
			}
			t.Fatalf("模型 %s 顶层字段往返不一致\n期望: %#v\n实际: %#v", id, want, got)
		}
	}
}

// countDuplicates 独立统计重复点位，避免测试与具体配置内容耦合。
func countDuplicates(models map[string]trcb.Model) int {
	n := 0
	for _, m := range models {
		seen := map[string]int{}
		for _, p := range m.Points {
			seen[p.ID]++
		}
		for _, c := range seen {
			if c > 1 {
				n++
			}
		}
	}
	return n
}

// ---- 写路径 ----

func TestSaveModelCreateAndUpdate(t *testing.T) {
	s := openStore(t)
	// 先有通道，否则模型引用不到
	if _, err := s.Seed(&conf.Config{
		Devices: map[string]conf.Device{"1": {P: "modbus", Rtu: conf.Rtu{Name: "/dev/ttyS0"}}},
	}); err != nil {
		t.Fatalf("播种通道: %v", err)
	}

	m := trcb.Model{
		ID: "m1", Device: "1", Name: "第一版",
		Points: []trcb.Point{
			{ID: "p1", Name: "a", Address: "1!400001!B!16"},
			{ID: "p2", Name: "b", Address: "1!400002!B!16"},
		},
	}
	if err := s.SaveModel(m); err != nil {
		t.Fatalf("创建: %v", err)
	}

	got, err := s.GetModel("m1")
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if got.Name != "第一版" || len(got.Points) != 2 {
		t.Fatalf("创建后内容不对: name=%q points=%d", got.Name, len(got.Points))
	}

	// 更新：改名 + 点位整体替换
	m.Name = "第二版"
	m.Points = []trcb.Point{{ID: "p3", Name: "c", Address: "1!400003!B!16"}}
	if err := s.SaveModel(m); err != nil {
		t.Fatalf("更新: %v", err)
	}

	got, err = s.GetModel("m1")
	if err != nil {
		t.Fatalf("更新后读取: %v", err)
	}
	if got.Name != "第二版" {
		t.Fatalf("名称未更新: %q", got.Name)
	}
	if len(got.Points) != 1 || got.Points[0].ID != "p3" {
		t.Fatalf("点位未被整体替换: %+v", got.Points)
	}
}

func TestSaveModelRejectsEmptyID(t *testing.T) {
	s := openStore(t)
	if err := s.SaveModel(trcb.Model{}); err == nil {
		t.Fatal("空模型 ID 应报错")
	}
}

func TestDeleteModel(t *testing.T) {
	s := openStore(t)
	if _, err := s.Seed(&conf.Config{
		Devices: map[string]conf.Device{"1": {P: "modbus"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveModel(trcb.Model{
		ID: "m1", Device: "1",
		Points: []trcb.Point{{ID: "p1", Address: "1!400001!B!16"}},
	}); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteModel("m1"); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if _, err := s.GetModel("m1"); err == nil {
		t.Fatal("删除后仍能读到")
	}

	// 点位也应一并清掉
	_, m, p, _ := s.Stats()
	if m != 0 || p != 0 {
		t.Fatalf("残留: %d 模型 / %d 点位", m, p)
	}
}

// TestChannelSaveRoundTrip 通道写读往返。
func TestChannelSaveRoundTrip(t *testing.T) {
	s := openStore(t)

	want := conf.Device{
		P:       "modbus-tcp",
		Address: "10.0.0.1:502",
		Delay:   150,
		TimeOut: 7,
		Rtu:     conf.Rtu{Name: "/dev/ttyS1", Baud: 19200, Size: 8, Parity: "E", StopBits: 1},
	}
	if err := s.SaveChannel("c1", want); err != nil {
		t.Fatalf("创建: %v", err)
	}

	got, err := s.GetChannel("c1")
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("往返不一致\n期望: %#v\n实际: %#v", want, got)
	}

	// 更新
	want.Rtu.Baud = 9600
	want.Delay = 0
	if err := s.SaveChannel("c1", want); err != nil {
		t.Fatalf("更新: %v", err)
	}
	got, _ = s.GetChannel("c1")
	if got.Rtu.Baud != 9600 || got.Delay != 0 {
		t.Fatalf("更新未生效: %#v", got)
	}

	// 空 ID 拒绝
	if err := s.SaveChannel("", want); err == nil {
		t.Fatal("空通道 ID 应报错")
	}

	// 删除
	if err := s.DeleteChannel("c1"); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if _, err := s.GetChannel("c1"); err == nil {
		t.Fatal("删除后仍能读到")
	}
}

// TestModelIDsByChannel 通道热更新需要知道哪些模型挂在上面。
func TestModelIDsByChannel(t *testing.T) {
	s := openStore(t)
	if _, err := s.Seed(&conf.Config{
		Devices: map[string]conf.Device{"1": {P: "modbus"}, "2": {P: "modbus"}},
	}); err != nil {
		t.Fatal(err)
	}

	for _, m := range []trcb.Model{
		{ID: "m1", Device: "1", Points: []trcb.Point{{ID: "a", Address: "1!400001!B!16"}}},
		{ID: "m2", Device: "1", Points: []trcb.Point{{ID: "b", Address: "1!400002!B!16"}}},
		{ID: "m3", Device: "2", Points: []trcb.Point{{ID: "c", Address: "1!400003!B!16"}}},
	} {
		if err := s.SaveModel(m); err != nil {
			t.Fatalf("保存 %s: %v", m.ID, err)
		}
	}

	ids, err := s.ModelIDsByChannel("1")
	if err != nil {
		t.Fatalf("查询: %v", err)
	}
	sort.Strings(ids)
	if len(ids) != 2 || ids[0] != "m1" || ids[1] != "m2" {
		t.Fatalf("通道 1 上的模型 = %v, 期望 [m1 m2]", ids)
	}
}

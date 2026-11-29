package initialize

import (
	"fmt"
	"testing"
	"time"

	"trcb/global"
	cfgsql "trcb/internal/adapter/store/config"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

func openConfigDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:initcfg_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: glogger.Default.LogMode(glogger.Silent),
	})
	if err != nil {
		t.Fatalf("打开内存库: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	return db
}

// TestLoadTopicsSplitsByDirection 入站规则决定订阅哪些主题，出站规则不参与订阅。
//
// 这段接线以前没有任何测试：配了规则却订阅不到是很容易犯的错，
// 而且只有现场真 broker 才暴露。
func TestLoadTopicsSplitsByDirection(t *testing.T) {
	db := openConfigDB(t)
	store, err := cfgsql.Open(db)
	if err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	global.GVA_CFGSTORE = store
	t.Cleanup(func() { global.GVA_CFGSTORE = nil })

	seed := []cfgsql.NorthTopic{
		{Direction: cfgsql.TopicIn, Topic: "platform/+/cmd", Script: "return msg", Enabled: true},
		{Direction: cfgsql.TopicIn, Topic: "vendor/x/y", Script: "return msg", Enabled: false},
		{Direction: cfgsql.TopicOut, Topic: "", Script: "return msg", Enabled: true},
	}
	for _, r := range seed {
		if _, err := store.SaveNorthTopic(r); err != nil {
			t.Fatalf("写规则失败: %v", err)
		}
	}

	ing, out, subs := loadTopics("fallback/topic")

	if ing == nil {
		t.Fatal("应构建入站适配器")
	}
	if out == nil {
		t.Fatal("应构建出站规则")
	}

	// 只订阅启用的入站主题；禁用规则与出站规则都不该出现在订阅里
	if len(subs) != 1 || subs[0] != "platform/+/cmd" {
		t.Fatalf("订阅主题 = %v，期望只有 platform/+/cmd", subs)
	}
	if len(ing.Topics()) != 1 {
		t.Fatalf("ingress 主题 = %v", ing.Topics())
	}

	// 出站规则不应影响订阅：再确认一次没有混入
	for _, s := range subs {
		if s == "fallback/topic" {
			t.Fatal("已配置入站规则时不该再订阅兜底主题")
		}
	}
}

// TestLoadTopicsFallbackWithoutRules 没配任何规则时退回 config.toml 的接收主题。
func TestLoadTopicsFallbackWithoutRules(t *testing.T) {
	db := openConfigDB(t)
	store, err := cfgsql.Open(db)
	if err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	global.GVA_CFGSTORE = store
	t.Cleanup(func() { global.GVA_CFGSTORE = nil })

	ing, out, subs := loadTopics("legacy/receive")

	if out != nil {
		t.Fatal("没有出站规则时应为 nil")
	}
	if len(subs) != 1 || subs[0] != "legacy/receive" {
		t.Fatalf("应退回兜底主题，实际 %v", subs)
	}
	// 兜底时 ingress 仍可用：报文按标准任务解析
	if ing == nil {
		t.Fatal("应返回可用的 ingress")
	}
	if _, ok, err := ing.Accept("legacy/receive", []byte(`{"Seq":"S1"}`)); err != nil || !ok {
		t.Fatalf("兜底应能解析标准报文: ok=%v err=%v", ok, err)
	}
}

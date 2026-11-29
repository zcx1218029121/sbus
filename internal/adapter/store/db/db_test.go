package db

import "testing"

// TestPurposesAreDistinctFiles 钉死一条硬性约束：不同用途绝不共用
// 同一个 SQLite 文件。
//
// SQLite 同一时刻只允许一个写者。编排引擎每推进一步都要写 branch，
// 若配置写入或参数写入落在同一个文件上，写锁会互相阻塞，
// 现场表现是随机的 "database is locked"——极难复现和定位。
//
// 这个测试的价值：将来有人图省事把表塞回同一个文件，CI 立刻红。
func TestPurposesAreDistinctFiles(t *testing.T) {
	all := Purposes()
	if len(all) < 4 {
		t.Fatalf("用途数量 = %d, 期望至少 4", len(all))
	}

	seen := make(map[string]Purpose, len(all))
	for _, p := range all {
		path := Path(p)
		if path == "" {
			t.Fatalf("用途 %s 没有配置物理路径", p)
		}
		if other, ok := seen[path]; ok {
			t.Fatalf("用途 %s 与 %s 共用同一个数据库文件 %q："+
				"SQLite 是单写者，会互相锁死", p, other, path)
		}
		seen[path] = p
	}
}

// TestOpenRejectsUnknownPurpose 未知用途必须报错，而不是静默打开一个空文件。
func TestOpenRejectsUnknownPurpose(t *testing.T) {
	if _, err := Open(Purpose("nope")); err == nil {
		t.Fatal("未知用途应返回错误")
	}
}

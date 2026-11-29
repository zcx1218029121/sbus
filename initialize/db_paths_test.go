package initialize

import "testing"

// TestDatabasePathsAreDistinct 钉死一条硬性约束：不同用途绝不共用
// 同一个 SQLite 文件。
//
// SQLite 同一时刻只允许一个写者。流程引擎每推进一步都要写
// branch.db，若配置写入或参数写入落在同一个文件上，写锁会互相阻塞，
// 现场表现是随机的 "database is locked"——而且极难复现和定位。
//
// 这个测试的价值在于：将来有人图省事把两张表塞进一个文件，CI 立刻红。
func TestDatabasePathsAreDistinct(t *testing.T) {
	paths := map[string]string{
		"config":      dbPathConfig,
		"branch":      dbPathBranch,
		"persistence": dbPathPersistence,
		"user":        dbPathUser,
	}

	seen := make(map[string]string, len(paths))
	for name, p := range paths {
		if p == "" {
			t.Fatalf("%s 的数据库路径为空", name)
		}
		if other, ok := seen[p]; ok {
			t.Fatalf("%s 与 %s 共用同一个数据库文件 %q："+
				"SQLite 是单写者，流程引擎与配置写入会互相锁死", name, other, p)
		}
		seen[p] = name
	}
}

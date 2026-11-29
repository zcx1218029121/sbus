// Package db 是数据库访问层的唯一入口。
//
// 它把两件事隔离在内部，调用方只说"我要配置库 / 流程库"，不关心文件名、
// PRAGMA、连接池，也不关心底下是哪种数据库。
//
// # 分库
//
// 每个用途一个独立文件。SQLite 同一时刻只允许一个写者，而编排引擎会
// 高频写 branch（每推进一步都落库）。如果配置写入、运行参数、用户表
// 挤在同一个文件里，写锁会互相阻塞，现场表现是随机的
// "database is locked"——极难复现。所以按写入者拆开。
//
// # 方言
//
// 目前只有 SQLite。将来要换 MySQL 或 PostgreSQL，只需替换 dialector
// 与 PRAGMA/连接池设置，所有调用方代码不动。
package db

import (
	"fmt"
	"log"
	"os"
	"sort"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

// Purpose 逻辑数据库的用途。调用方用它表达"我要哪一类数据"，
// 而不是"我要哪个文件"。
type Purpose string

const (
	// Config 物模型配置（HTTP 写接口，低频）
	Config Purpose = "config"
	// Branch 流程 / 分支实例（编排引擎，高频）
	Branch Purpose = "branch"
	// Params 运行参数（Lua ctx.set，中频）
	Params Purpose = "params"
	// User 用户表（几乎只读）
	User Purpose = "user"
)

// fileOf 把用途映射到物理文件。这就是"分库"的具体细节，
// 只在本包内可见。
var fileOf = map[Purpose]string{
	Config: "sqldb/config.db",
	Branch: "sqldb/branch.db",
	Params: "sqldb/persistence.db",
	User:   "sqldb/user.db",
}

// Path 返回用途对应的物理路径。仅供日志与诊断使用，
// 业务代码不应依赖它。
func Path(p Purpose) string { return fileOf[p] }

// Purposes 返回全部用途（按名称排序），供启动日志遍历与自检。
func Purposes() []Purpose {
	out := make([]Purpose, 0, len(fileOf))
	for p := range fileOf {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Opener 打开一个用途的数据库。
//
// 现在只有 SQLite 实现。定义成接口是为了让"换库"只发生在这一层，
// 也让测试可以替换成内存实现。
type Opener interface {
	Open(p Purpose) (*gorm.DB, error)
}

var opener Opener = sqliteOpener{}

// Use 替换打开器（测试或将来接入其它数据库时使用）。
func Use(o Opener) { opener = o }

// Open 打开指定用途的数据库。
func Open(p Purpose) (*gorm.DB, error) {
	if _, ok := fileOf[p]; !ok {
		return nil, fmt.Errorf("db: 未知的数据库用途 %q", p)
	}
	return opener.Open(p)
}

// MustOpen 打开数据库，失败直接 panic。
// 启动期拿不到数据库属于配置/环境错误，继续跑只会更糟。
func MustOpen(p Purpose) *gorm.DB {
	d, err := Open(p)
	if err != nil {
		panic(err)
	}
	return d
}

// sqliteOpener 是当前唯一的实现。
type sqliteOpener struct{}

func (sqliteOpener) Open(p Purpose) (*gorm.DB, error) {
	path := fileOf[p]

	d, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: newLogger()})
	if err != nil {
		return nil, fmt.Errorf("打开数据库 %s 失败: %w", path, err)
	}

	// SQLite 专有设置，被隔离在这里：
	//   WAL              读写不互相饿死
	//   busy_timeout     遇到写锁等待 5s，而不是立刻失败
	//   synchronous      WAL 下的合理折中，掉电最多丢最后一笔
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	} {
		if err := d.Exec(pragma).Error; err != nil {
			log.Printf("[db] %s 执行 %s 失败: %v", path, pragma, err)
		}
	}

	// SQLite 是单写者。连接池收成 1，用串行化换取"永不出现 database is locked"。
	// 这几个库的数据量都很小，串行化没有可感知的性能代价。
	if sqlDB, err := d.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
	}

	return d, nil
}

func newLogger() glogger.Interface {
	return glogger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		glogger.Config{IgnoreRecordNotFoundError: true},
	)
}

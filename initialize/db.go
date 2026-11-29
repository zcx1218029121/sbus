package initialize

import (
	"fmt"
	"log"
	"os"

	"trcb/global"
	"trcb/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

// 数据库文件路径。**每个用途一个独立文件，绝不共用。**
//
// SQLite 同一时刻只允许一个写者。流程引擎会频繁写 branch.db——每一步的
// stage / result / done 都要落库——如果物模型配置、运行参数、用户表也挤在
// 同一个文件里，写锁会互相阻塞，现场表现就是随机的 "database is locked"。
//
// 因此按写入者拆开：
//
//	物模型配置读写   -> config.db       （HTTP 写接口，低频）
//	流程/分支实例    -> branch.db       （编排引擎，高频）
//	运行参数         -> persistence.db  （Lua ctx.set，中频）
//	用户表           -> user.db         （几乎只读）
const (
	dbPathConfig      = "sqldb/config.db"
	dbPathBranch      = "sqldb/branch.db"
	dbPathPersistence = "sqldb/persistence.db"
	dbPathUser        = "sqldb/user.db"
)

// openSQLite 打开一个独立的 SQLite 数据库并统一并发参数。
//
//   - journal_mode=WAL     读写不互相饿死
//   - busy_timeout=5000    遇到写锁等待 5s，而不是立刻返回错误
//   - synchronous=NORMAL   WAL 下的合理折中，掉电最多丢最后一笔
//   - MaxOpenConns(1)      SQLite 是单写者。连接池收成 1，用串行化换取
//     "永不出现 database is locked"。这几个库的数据量都很小，
//     串行化没有可感知的性能代价。
func openSQLite(path string, newLogger glogger.Interface) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(fmt.Errorf("打开数据库 %s 失败: %w", path, err))
	}

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	} {
		if err := db.Exec(pragma).Error; err != nil {
			log.Printf("[db] %s 执行 %s 失败: %v", path, pragma, err)
		}
	}

	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
	}

	return db
}

// DB 初始化运行期数据库。
func DB() {
	newLogger := glogger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags), // io writer
		glogger.Config{
			IgnoreRecordNotFoundError: true,
		},
	)
	initPersistence(newLogger)
	// 分支管理器的 db
	initbranchdb(newLogger)
	//换电柜用户名密码保存
	initUserDb(newLogger)
}

// 初始化参数信息
func initPersistence(newLogger glogger.Interface) {
	db := openSQLite(dbPathPersistence, newLogger)
	global.GVA_PARAMS = model.NewModel(db)
	global.GVA_PARAMS.AutoMigrate()
}

// 编排引擎的 db
func initbranchdb(newLogger glogger.Interface) {
	global.GVA_Branchdb = openSQLite(dbPathBranch, newLogger)
}

// 用户表
func initUserDb(newLogger glogger.Interface) {
	pwdDB := openSQLite(dbPathUser, newLogger)
	pwdDB.AutoMigrate(&model.User{})
	global.GVA_USER_DB = pwdDB
}

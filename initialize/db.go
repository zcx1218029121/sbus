package initialize

import (
	"log"
	"os"
	"trcb/global"
	"trcb/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

// 初始化数据库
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
	db, err := gorm.Open(sqlite.Open("sqldb/persistence.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	} else {
		_ = db.Exec("PRAGMA journal_mode=WAL;")
	}
	global.GVA_PARAMS = model.NewModel(db)
	global.GVA_PARAMS.AutoMigrate()

}
func initbranchdb(newLogger glogger.Interface) {
	branchdb, err := gorm.Open(sqlite.Open("sqldb/branch.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	}

	global.GVA_Branchdb = branchdb

}
func initUserDb(newLogger glogger.Interface) {
	pwdDB, err := gorm.Open(sqlite.Open("sqldb/user.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	}
	pwdDB.AutoMigrate(&model.User{})
	global.GVA_USER_DB = pwdDB
}

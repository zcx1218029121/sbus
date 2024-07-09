package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/internal/branch"
	"trcb/logger"
	"trcb/model"

	// 引入解析modbus解析驱动
	_ "trcb/mb"
	// 引入解析645解析驱动
	_ "trcb/p645"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

var (
	VERSION             = "NONE"
	BUILDTIME    string = "NONE"
	BUILDCOMMIT  string = "NONE"
	BUILDBRANCH  string = "NONE"
	BUILDREFNAME string = "NONE"
	GOVERSION    string = "NONE"
)

func main() {

	// 解析出程序所在的目录

	newLogger := glogger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags), // io writer
		glogger.Config{
			IgnoreRecordNotFoundError: true,
		},
	)
	global.Barriers = trcb.NewBarriers()
	// 参数持久化 db
	db, err := gorm.Open(sqlite.Open("sqldb/persistence.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	} else {
		_ = db.Exec("PRAGMA journal_mode=WAL;")
	}

	// 分支管理器的 db
	branchdb, err := gorm.Open(sqlite.Open("sqldb/branch.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	}

	//换电柜用户名密码保存
	pwdDB, err := gorm.Open(sqlite.Open("sqldb/user.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	}

	//初始化表
	pwdDB.AutoMigrate(&model.User{})
	//将连接放入缓存中
	global.GVA_USER_DB = pwdDB
	// 查询用户名为root的用户是否存在
	var user model.User
	if err := pwdDB.Where("username = ?", "root").First(&user).Error; err != nil {
		logger.Error("Failed to find user with username 'root': ", err)
	}
	//初始化检查默认为1
	if err := pwdDB.Model(&user).Update("check_status", 1).Error; err != nil {
		// Handle the error
		logger.Error("Failed to update check_status: ", err)
	}
	// banner
	fmt.Printf(banner(), VERSION, BUILDBRANCH, BUILDCOMMIT, BUILDTIME, GOVERSION)
	// 初始化配置文件
	global.GVA_VP = core.Viper()

	path := "/data/data/com.termux/files/home/sbus/sbus-linux-arm-0.0.1"
	if global.GVA_CONFIG.Lua != "" {
		path = global.GVA_CONFIG.Lua
	}
	path = filepath.Join(path, "lua")
	global.LUA_PATH = fmt.Sprintf("package.path = '%s/' .. [[/?.lua]] ", path)
	println(global.LUA_PATH)

	logPath := "./data/gateway.log"
	if global.GVA_CONFIG.Local.LogFile != "" {
		logPath = global.GVA_CONFIG.Local.LogFile
	}
	// 初始化日志
	_ = logger.Init(logger.Settings{
		Level:       global.GVA_CONFIG.Local.Log,
		Filename:    logPath,
		RollingDays: 10,
	})
	// 初始化全局状态存储
	global.GVA_STORE = trcb.NewStatsStorage()
	//创建Dms 管理器
	global.GVA_DMS = trcb.NewDeviceModels()
	global.GVA_PARAMS = model.NewModel(db)
	// 自动创建表 同时构建缓存
	global.GVA_PARAMS.AutoMigrate()
	//开启充放电检查默认10秒检查1次
	go core.ChargeCheck()
	// 建立连接
	global.GVA_DS = core.BuildDevices(global.GVA_CONFIG.Devices)
	// 初始化采集器
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.InitMode, global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS)
	// 初始化 http 服务路由
	branchChannel, cli := core.BuildBranchChannel(global.GVA_CONFIG)
	global.GVA_CLI = cli
	r := core.Routers()
	if branchChannel != nil {
		// 挂载
		if global.GVA_CONFIG.BranchMannager.Mount == "" {
			r.POST("/branch", branchChannel.Mount)
		} else {
			r.POST(global.GVA_CONFIG.BranchMannager.Mount, branchChannel.Mount)
		}
	}
	go branch.NewBranchMannager(branchdb, branchChannel, branch.NewExecution(0)).Start()
	if global.GVA_CLI != nil {
		go core.ReportParams()
		// 全量数据上送
		go core.ReportPoint(global.GVA_CONFIG.Full)
		// 变换数据上送
		go core.ReportOnChange(global.GVA_CONFIG.Full.Model...)
	}
	if global.GVA_CONFIG.Local.Port == "" {
		r.Run(":9998")
	} else {
		r.Run(global.GVA_CONFIG.Local.Port)
	}

}
func banner() string {
	return `
-------------------------------------------
 _____ ____  _    _  _____ 
/  ___|  _ \| |  | |/ ____|
| (___| |_) | |  | | (___  
\___ \|  _ <| |  | |\___ \ 
____) | |_) | |__| |____) |
|_____|____/ \____/|_____/ 	  

Version:     %s
Branch:      %s
Commit:      %s
Build Time:  %s
Go Version:  %s
-------------------------------------------
		`
}

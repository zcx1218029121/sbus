package main

import (
	"fmt"
	"log"
	"os"
	"time"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/internal/branch"
	"trcb/logger"
	"trcb/model"
	"trcb/response"

	// 引入解析modbus解析驱动
	_ "trcb/mb"
	// 引入解析645解析驱动
	_ "trcb/p645"

	"github.com/gin-gonic/gin"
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
	newLogger := glogger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags), // io writer
		glogger.Config{
			IgnoreRecordNotFoundError: true,
		},
	)
	// 参数持久化 db
	db, err := gorm.Open(sqlite.Open("persistence.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	}
	// 分支管理器的 db
	branchdb, err := gorm.Open(sqlite.Open("branch.db"), &gorm.Config{Logger: newLogger})
	if err != nil {
		panic(err)
	}

	// banner
	fmt.Printf(banner(), VERSION, BUILDBRANCH, BUILDCOMMIT, BUILDTIME, GOVERSION)
	// 初始化配置文件
	global.GVA_VP = core.Viper()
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
	global.GVA_PARAMS = model.NewModel(db)
	// 自动创建表 同时构建缓存
	global.GVA_PARAMS.AutoMigrate()

	// 参数刷新线程
	go func() {
		for {
			time.Sleep(500 * time.Millisecond)
			global.GVA_PARAMS.Refresh()
		}
	}()
	// 初始化 http 服务路由
	branchChannel, cli := core.BuildBranchChannel(global.GVA_CONFIG)
	global.GVA_CLI = cli
	r := core.Routers()
	r.POST("/api/report", func(ctx *gin.Context) {
		var model []*trcb.Model
		err := ctx.BindJSON(&model)
		if err != nil {
			response.FailWithMessage(err.Error(), ctx)
		}
		for _, m := range model {
			global.GVA_STORE.Set(m)
		}
		response.Ok(ctx)

	})

	if branchChannel != nil {
		// 挂载
		if global.GVA_CONFIG.BranchMannager.Mount == "" {
			r.POST("/branch", branchChannel.Mount)
		} else {
			r.POST(global.GVA_CONFIG.BranchMannager.Mount, branchChannel.Mount)
		}
	}
	go branch.NewBranchMannager(branchdb, branchChannel, branch.NewExecution(1)).Start()

	if global.GVA_CLI != nil {
		go core.ReportParams()
		//go core.ReportPoint()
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
██████    ███████     ███████    ████████
██░░░░██  ██░░░░░██  ░██░░░░██  ░██░░░░░ 
██    ░░  ██     ░░██░██   ░██  ░██      
░██       ░██      ░██░███████  ░███████ 
░██       ░██      ░██░██░░░██  ░██░░░░  
░░██    ██░░██     ██ ░██ ░░██  ░██      
░░██████  ░░███████   ░██ ░░██  ░████████
░░░░░░    ░░░░░░░     ░░    ░░   ░░░░░░░░ 	 

Version:     %s
Branch:      %s
Commit:      %s
Build Time:  %s
Go Version:  %s
-------------------------------------------
		`
}

package initialize

import (
	"trcb/global"
	"trcb/internal/adapter/store/db"
	"trcb/model"
)

// DB 初始化运行期数据库。
//
// 具体是哪个文件、开了哪些 PRAGMA、连接池多大，都由 db 包决定；
// 这里只声明"需要哪几个用途的库"。
func DB() {
	// 运行参数（Lua ctx.set / 上报间隔等）
	global.GVA_PARAMS = model.NewModel(db.MustOpen(db.Params))
	global.GVA_PARAMS.AutoMigrate()

	// 编排引擎的流程 / 分支实例
	global.GVA_Branchdb = db.MustOpen(db.Branch)

	// 换电柜用户名密码
	userDB := db.MustOpen(db.User)
	userDB.AutoMigrate(&model.User{})
	global.GVA_USER_DB = userDB
}

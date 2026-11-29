package initialize

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"trcb/global"
	"trcb/internal/branch"
	"trcb/logger"
)

// 创建 执行器
func Execution() {
	// Lua 环境必须无条件初始化。
	//
	// 原来只在 BranchMannager.Type == 0（MQTT 模式）时才设置 LUA_PATH，
	// 但计算点（Point.Ca）的求值发生在采集循环里，与上报走 MQTT 还是
	// HTTP 回调毫无关系。走 HTTP 模式时 LUA_PATH 为空，所有计算点都会
	// 因为 require("resp") 失败而恒为 0。
	path()
	execution()

}
func path() {

	exePath, err := os.Executable()
	if err != nil {
		// 处理错误
		logger.Error("获取程序路径失败 采用默认路径 /bin/lua")
		exePath = "/bin"
	}
	dir := filepath.Dir(exePath)
	path := dir + "/lua"
	// 兼容 windows 路径 转换
	path = strings.ReplaceAll(path, "\\", "/")
	if global.GVA_CONFIG.Lua != "" {
		path = global.GVA_CONFIG.Lua
	}
	global.LUA_PATH = fmt.Sprintf("package.path = '%s/' .. [[/?.lua]] ", path)
	logger.WithField("LUA_PATH", "🏡").Infof(fmt.Sprintf(" 🏡 LUA_PATH 🏡 [%s]", global.LUA_PATH))
}
func execution() {
	global.Execution = branch.NewExecution(global.GVA_CONFIG.BranchMannager.Type, global.Timeout)
}

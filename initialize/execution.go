package initialize

import (
	"fmt"
	"path/filepath"
	"trcb/global"
	"trcb/internal/branch"
)

// 创建 执行器
func Execution() {
	// lua 相关设置

	if global.GVA_CONFIG.BranchMannager.Type == 0 {
		path()

	}
	execution()

}
func path() {
	path := "/data/data/com.termux/files/home/sbus/sbus-linux-arm-0.0.1"
	if global.GVA_CONFIG.Lua != "" {
		path = global.GVA_CONFIG.Lua
	}
	path = filepath.Join(path, "lua")
	global.LUA_PATH = fmt.Sprintf("package.path = '%s/' .. [[/?.lua]] ", path)
}
func execution() {
	global.Execution = branch.NewExecution(global.GVA_CONFIG.BranchMannager.Type, global.Timeout)
}

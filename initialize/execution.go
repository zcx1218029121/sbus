package initialize

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

	exePath, err := os.Executable()
	if err != nil {
		// 处理错误
	}
	dir := filepath.Dir(exePath)
	path := dir + "/lua"
	path = strings.ReplaceAll(path, "\\", "/")
	if global.GVA_CONFIG.Lua != "" {
		path = global.GVA_CONFIG.Lua
	}
	global.LUA_PATH = fmt.Sprintf("package.path = '%s/' .. [[/?.lua]] ", path)
	println(global.LUA_PATH)
}
func execution() {
	global.Execution = branch.NewExecution(global.GVA_CONFIG.BranchMannager.Type, global.Timeout)
}

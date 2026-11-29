// Package web 托管前端静态资源。
//
// 构建产物通过 go:embed 打进二进制。选同源宿主而非独立静态服务，是因为
// 现场是内网/离线环境：多一个服务就多一个部署面、升级面和 CORS 问题。
//
// 构建方式（在 web/ 目录执行）：
//
//	npm install
//	npm run build     // 产物写入 web/dist
//
// dist 随仓库提交，保证没有 Node 的机器也能直接 go build。
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var assets embed.FS

// FS 返回 dist 子文件系统，根目录即站点根。
func FS() (fs.FS, error) {
	return fs.Sub(assets, "dist")
}

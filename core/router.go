package core

import (
	"io"
	"io/fs"
	"net/http"
	"strings"

	"trcb/global"
	"trcb/internal/router"
	"trcb/logger"
	"trcb/web"

	"github.com/gin-gonic/gin"
)

func Routers() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	Router := gin.Default()

	// 对设备密码进行校验
	if len(global.GVA_CONFIG.Local.Accouts) != 0 {
		Router.Use(gin.BasicAuth(global.GVA_CONFIG.Local.Accouts))
	}

	api := Router.Group("/api")
	// 登录会话校验：未启用认证时自动放行，保持旧行为
	api.Use(router.RequireSession())
	{
		router.RouterGroupApp.ReadRouter.Init(api)
		router.RouterGroupApp.WriteRouter.Init(api)
		router.RouterGroupApp.SysRouter.Init(api)
		router.RouterGroupApp.ConfigRouter.Init(api)
		router.RouterGroupApp.BusRouter.Init(api)
	}

	mountWeb(Router)

	return Router
}

// mountWeb 把内嵌的前端挂到根路径，并为单页应用提供 history fallback。
//
// 规则：
//   - /api 开头的未匹配请求返回 JSON 404，绝不能落到 index.html
//     （否则前端会拿一段 HTML 去 JSON.parse，报错信息完全误导）
//   - 其它路径先尝试命中静态文件，命中不到就回 index.html
//     （支持直接刷新 /models/xxx 这类前端路由）
func mountWeb(r *gin.Engine) {
	sub, err := web.FS()
	if err != nil {
		logger.Warnf("内嵌前端不可用，仅提供 API: %v", err)
		return
	}

	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path

		if strings.HasPrefix(p, "/api") {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "data": nil, "msg": "接口不存在"})
			return
		}

		name := strings.TrimPrefix(p, "/")
		if name == "" || !fileExists(sub, name) {
			name = "index.html" // SPA fallback
		}

		// 构建产物文件名带内容哈希，可以长缓存
		if strings.HasPrefix(name, "assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}

		serveFromFS(c, sub, name)
	})
}

func fileExists(sub fs.FS, name string) bool {
	st, err := fs.Stat(sub, name)
	return err == nil && !st.IsDir()
}

// serveFromFS 输出单个静态文件。
//
// 没有用 gin 的 FileFromFS / http.FileServer：它们对 index.html 会做
// 301 重定向到 "./"，单页应用的根路径会因此白屏。
func serveFromFS(c *gin.Context, sub fs.FS, name string) {
	f, err := sub.Open(name)
	if err != nil {
		c.String(http.StatusNotFound, "not found")
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil || st.IsDir() {
		c.String(http.StatusNotFound, "not found")
		return
	}

	if rs, ok := f.(io.ReadSeeker); ok {
		// ServeContent 会按扩展名推断 Content-Type，并处理 Range 请求
		http.ServeContent(c.Writer, c.Request, name, st.ModTime(), rs)
		return
	}

	data, err := io.ReadAll(f)
	if err != nil {
		c.String(http.StatusInternalServerError, "read error")
		return
	}
	c.Data(http.StatusOK, "application/octet-stream", data)
}

package router

import (
	"net/http"
	"strings"
	"time"

	"trcb/global"
	"trcb/internal/auth"

	"github.com/gin-gonic/gin"
)

// authConfig 返回认证配置与是否启用。
func authConfig() (username, password string, ttl time.Duration, enabled bool) {
	cfg := global.GVA_CONFIG
	if cfg == nil {
		return "", "", 0, false
	}
	a := cfg.Auth
	if a.Username == "" || a.Password == "" {
		return "", "", 0, false
	}

	hours := a.SessionHours
	if hours <= 0 {
		hours = 12
	}
	return a.Username, a.Password, time.Duration(hours) * time.Hour, true
}

// AuthEnabled 供启动日志与前端判断使用。
func AuthEnabled() bool {
	_, _, _, ok := authConfig()
	return ok
}

// publicPath 不需要登录的接口。
//
//   - login / logout / me：登录流程本身
//   - /api/bus/ws：从机接入总线，用共享密钥认证，不能要求登录
//   - /api/fun：远端执行步骤入口，已限制只能本机访问
func publicPath(p string) bool {
	switch p {
	case "/api/v1/login", "/api/v1/logout", "/api/v1/me", "/api/fun", "/api/bus/ws":
		return true
	}
	return false
}

// RequireSession 对 /api 下的接口做会话校验。
func RequireSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		username, password, _, enabled := authConfig()
		if !enabled {
			c.Next()
			return
		}
		if publicPath(c.Request.URL.Path) {
			c.Next()
			return
		}

		token, err := c.Cookie(auth.CookieName)
		if err != nil || strings.TrimSpace(token) == "" {
			abortUnauthorized(c)
			return
		}
		if _, ok := auth.Verify(token, username, password, time.Now()); !ok {
			abortUnauthorized(c)
			return
		}
		c.Next()
	}
}

func abortUnauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
		"code": http.StatusUnauthorized,
		"data": nil,
		"msg":  "未登录或登录已过期",
	})
}

package api

import (
	"net/http"
	"strings"
	"time"

	"trcb/global"
	"trcb/internal/auth"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// AuthApi 控制台登录。
type AuthApi struct{}

func authConf() (username, password string, ttl time.Duration, enabled bool) {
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

// Me 当前会话状态。前端用它决定是否跳登录页。
func (a *AuthApi) Me(ctx *gin.Context) {
	username, password, _, enabled := authConf()
	if !enabled {
		response.OkWithData(gin.H{"authEnabled": false, "authed": true, "user": "anonymous"}, ctx)
		return
	}

	token, err := ctx.Cookie(auth.CookieName)
	if err != nil || strings.TrimSpace(token) == "" {
		response.OkWithData(gin.H{"authEnabled": true, "authed": false}, ctx)
		return
	}

	s, ok := auth.Verify(token, username, password, time.Now())
	if !ok {
		response.OkWithData(gin.H{"authEnabled": true, "authed": false}, ctx)
		return
	}
	response.OkWithData(gin.H{"authEnabled": true, "authed": true, "user": s.User}, ctx)
}

// Login 用户名密码换会话 cookie。
func (a *AuthApi) Login(ctx *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}

	username, password, ttl, enabled := authConf()
	if !enabled {
		// 未配置账号密码：直接放行，提示无需登录
		response.OkWithData(gin.H{"authEnabled": false, "user": "anonymous"}, ctx)
		return
	}

	if req.Username != username || !auth.EqualPassword(req.Password, password) {
		// 拖慢暴力尝试
		time.Sleep(300 * time.Millisecond)
		response.FailWithMessage("用户名或密码错误", ctx)
		return
	}

	token, err := auth.Issue(username, password, ttl)
	if err != nil {
		response.FailWithMessage("签发会话失败: "+err.Error(), ctx)
		return
	}

	ctx.SetSameSite(http.SameSiteLaxMode)
	ctx.SetCookie(auth.CookieName, token, int(ttl.Seconds()), "/", "", false, true)
	response.OkWithData(gin.H{"authEnabled": true, "user": username}, ctx)
}

// Logout 清除会话。
func (a *AuthApi) Logout(ctx *gin.Context) {
	ctx.SetSameSite(http.SameSiteLaxMode)
	ctx.SetCookie(auth.CookieName, "", -1, "/", "", false, true)
	response.Ok(ctx)
}

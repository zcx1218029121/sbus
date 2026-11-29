package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trcb/conf"
	"trcb/global"

	"github.com/gin-gonic/gin"
)

// TestEmbeddedWebIsServed 验证内嵌前端能被正确托管。
//
// 三条不能退让的规则：
//  1. 根路径返回真正的 index.html（说明 go:embed 生效、dist 已提交）
//  2. 前端路由直接刷新（如 /models/abc）要回 index.html，否则 history 模式白屏
//  3. /api 下的未知路径必须回 JSON 404，绝不能落到 index.html
//     ——否则前端会拿一段 HTML 去 JSON.parse，报错信息完全误导
func TestEmbeddedWebIsServed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	global.GVA_CONFIG = &conf.Config{}
	r := Routers()

	t.Run("根路径返回页面", func(t *testing.T) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

		if w.Code != http.StatusOK {
			t.Fatalf("状态码 = %d", w.Code)
		}
		if !strings.Contains(w.Body.String(), `id="app"`) {
			t.Fatalf("响应不是前端页面: %s", truncate(w.Body.String()))
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("Content-Type = %q, 期望 text/html", ct)
		}
	})

	t.Run("前端路由刷新走 SPA fallback", func(t *testing.T) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/models/abc123", nil))

		if w.Code != http.StatusOK {
			t.Fatalf("状态码 = %d", w.Code)
		}
		if !strings.Contains(w.Body.String(), `id="app"`) {
			t.Fatalf("没有回退到 index.html: %s", truncate(w.Body.String()))
		}
	})

	t.Run("未知 API 返回 JSON 404", func(t *testing.T) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/definitely-not-exist", nil))

		if w.Code != http.StatusNotFound {
			t.Fatalf("状态码 = %d, 期望 404", w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("Content-Type = %q, 期望 application/json", ct)
		}
		if !strings.Contains(w.Body.String(), `"code":404`) {
			t.Fatalf("响应体不是约定格式: %s", truncate(w.Body.String()))
		}
	})
}

func truncate(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

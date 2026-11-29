package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"trcb"
	"trcb/conf"
	"trcb/global"
	"trcb/internal/adapter/store/config"
	"trcb/internal/api"
	"trcb/internal/app/configsvc"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

type nopApplier struct{}

func (nopApplier) Apply(trcb.Model) bool                               { return true }
func (nopApplier) Remove(string) bool                                  { return true }
func (nopApplier) ApplyChannel(string, conf.Device, []trcb.Model) bool { return true }

// setup 装配一个不依赖硬件的配置接口环境。
func setup(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dsn := fmt.Sprintf("file:api_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: glogger.Default.LogMode(glogger.Silent),
	})
	if err != nil {
		t.Fatalf("打开内存库: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)

	store, err := config.Open(db)
	if err != nil {
		t.Fatalf("建表: %v", err)
	}
	if _, err := store.Seed(&conf.Config{
		Devices: map[string]conf.Device{
			"1": {P: "modbus", Rtu: conf.Rtu{Name: "/dev/ttyS0"}},
		},
	}); err != nil {
		t.Fatalf("播种通道: %v", err)
	}

	global.GVA_CFGSTORE = store
	svc := configsvc.New(store, nopApplier{})
	svc.HasProtocol = func(p string) bool { return p == "modbus" || p == "modbus-tcp" || p == "645" }
	global.GVA_CFGSVC = svc

	r := gin.New()
	g := r.Group("/api")
	v1 := g.Group("/v1")
	h := &api.ConfigApi{}
	v1.GET("/models", h.ListModels)
	v1.GET("/models/:id", h.GetModel)
	v1.PUT("/models/:id", h.PutModel)
	v1.DELETE("/models/:id", h.DeleteModel)
	v1.POST("/models/validate", h.ValidateModel)
	v1.GET("/channels", h.ListChannels)
	v1.PUT("/channels/:id", h.PutChannel)
	v1.DELETE("/channels/:id", h.DeleteChannel)
	return r
}

func do(t *testing.T, r *gin.Engine, method, path string, body any) map[string]any {
	t.Helper()

	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("编码请求: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应 (%s %s): %v, body=%s", method, path, err, w.Body.String())
	}
	return out
}

// TestPutModelThenRead 完整写读闭环，验证前端可用的 JSON 契约。
func TestPutModelThenRead(t *testing.T) {
	r := setup(t)

	body := map[string]any{
		"device": "1",
		"name":   "电池仓",
		"points": []map[string]any{
			{"id": "1#SOC", "name": "SOC", "address": "1!400152!B!16", "rate": 1},
			{"id": "1#power", "name": "power", "ca": "return dm['1#SOC']/100"},
		},
	}

	out := do(t, r, http.MethodPut, "/api/v1/models/m1", body)
	if code := out["code"].(float64); code != 200 {
		t.Fatalf("PUT 失败: %v", out)
	}

	out = do(t, r, http.MethodGet, "/api/v1/models/m1", nil)
	if code := out["code"].(float64); code != 200 {
		t.Fatalf("GET 失败: %v", out)
	}
	m := out["data"].(map[string]any)
	if m["name"] != "电池仓" {
		t.Fatalf("name = %v", m["name"])
	}
	if pts := m["points"].([]any); len(pts) != 2 {
		t.Fatalf("点位数 = %d, 期望 2", len(pts))
	}

	out = do(t, r, http.MethodGet, "/api/v1/models", nil)
	if list := out["data"].([]any); len(list) != 1 {
		t.Fatalf("列表数量 = %d, 期望 1", len(list))
	}
}

// TestPutRejectedDoesNotPersist 校验失败必须返回 issues 且不落库。
func TestPutRejectedDoesNotPersist(t *testing.T) {
	r := setup(t)

	body := map[string]any{
		"device": "1",
		"points": []map[string]any{
			{"id": "dup", "address": "1!400001!B!16"},
			{"id": "dup", "address": "1!400002!B!16"},
		},
	}

	out := do(t, r, http.MethodPut, "/api/v1/models/m1", body)
	if code := out["code"].(float64); code == 200 {
		t.Fatalf("重复点位 ID 不应写入成功: %v", out)
	}
	data := out["data"].(map[string]any)
	if data["errors"].(float64) == 0 {
		t.Fatalf("应返回 errors>0: %v", data)
	}

	// 未落库
	out = do(t, r, http.MethodGet, "/api/v1/models/m1", nil)
	if code := out["code"].(float64); code == 200 {
		t.Fatalf("坏配置不应落库: %v", out)
	}
}

// TestValidateEndpointHasNoSideEffect 预检接口不能写入。
func TestValidateEndpointHasNoSideEffect(t *testing.T) {
	r := setup(t)

	body := map[string]any{
		"device": "1",
		"points": []map[string]any{{"id": "p1", "address": "1!400001!B!16"}},
	}
	out := do(t, r, http.MethodPost, "/api/v1/models/validate", body)
	if code := out["code"].(float64); code != 200 {
		t.Fatalf("预检失败: %v", out)
	}
	if rep := out["data"].(map[string]any); rep["errors"].(float64) != 0 {
		t.Fatalf("应通过预检: %v", rep)
	}

	out = do(t, r, http.MethodGet, "/api/v1/models", nil)
	if list := out["data"].([]any); len(list) != 0 {
		t.Fatalf("预检不应落库, 实际 %d 条", len(list))
	}
}

// TestDeleteModel 删除后列表为空。
func TestDeleteModel(t *testing.T) {
	r := setup(t)

	body := map[string]any{
		"device": "1",
		"points": []map[string]any{{"id": "p1", "address": "1!400001!B!16"}},
	}
	if out := do(t, r, http.MethodPut, "/api/v1/models/m1", body); out["code"].(float64) != 200 {
		t.Fatalf("PUT 失败: %v", out)
	}
	if out := do(t, r, http.MethodDelete, "/api/v1/models/m1", nil); out["code"].(float64) != 200 {
		t.Fatalf("DELETE 失败: %v", out)
	}
	out := do(t, r, http.MethodGet, "/api/v1/models", nil)
	if list := out["data"].([]any); len(list) != 0 {
		t.Fatalf("删除后仍有 %d 条", len(list))
	}
}

// TestListChannels 通道只读接口。
func TestListChannels(t *testing.T) {
	r := setup(t)

	out := do(t, r, http.MethodGet, "/api/v1/channels", nil)
	if code := out["code"].(float64); code != 200 {
		t.Fatalf("失败: %v", out)
	}
	chans := out["data"].(map[string]any)
	if _, ok := chans["1"]; !ok {
		t.Fatalf("通道 1 缺失: %v", chans)
	}
}

// TestPutChannel 通道写接口：能落库并热应用。
func TestPutChannel(t *testing.T) {
	r := setup(t)

	out := do(t, r, http.MethodPut, "/api/v1/channels/3", map[string]any{
		"p":       "modbus-tcp",
		"address": "10.0.0.9:502",
	})
	if code := out["code"].(float64); code != 200 {
		t.Fatalf("PUT 通道失败: %v", out)
	}

	out = do(t, r, http.MethodGet, "/api/v1/channels", nil)
	chans := out["data"].(map[string]any)
	if _, ok := chans["3"]; !ok {
		t.Fatalf("通道 3 未落库: %v", chans)
	}
}

// TestPutChannelRejected 协议不支持时必须被拦下。
func TestPutChannelRejected(t *testing.T) {
	r := setup(t)

	out := do(t, r, http.MethodPut, "/api/v1/channels/3", map[string]any{
		"p": "iec61850",
	})
	if code := out["code"].(float64); code == 200 {
		t.Fatalf("未知协议不应写入成功: %v", out)
	}
}

// TestDeleteChannelRefusedWhenReferenced 被模型引用的通道拒绝删除。
func TestDeleteChannelRefusedWhenReferenced(t *testing.T) {
	r := setup(t)

	// 建一个挂在通道 1 上的模型
	body := map[string]any{
		"device": "1",
		"points": []map[string]any{{"id": "p1", "address": "1!400001!B!16"}},
	}
	if out := do(t, r, http.MethodPut, "/api/v1/models/m1", body); out["code"].(float64) != 200 {
		t.Fatalf("PUT 模型失败: %v", out)
	}

	out := do(t, r, http.MethodDelete, "/api/v1/channels/1", nil)
	if code := out["code"].(float64); code == 200 {
		t.Fatalf("被引用的通道不应删除成功: %v", out)
	}
}

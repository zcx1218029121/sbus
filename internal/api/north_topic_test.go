package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"trcb/internal/api"
	"trcb/internal/seam"

	"github.com/gin-gonic/gin"
)

// frameCodec 测试用协议：声明两种帧类型。
type frameCodec struct{}

func (frameCodec) Name() string { return "frame-test" }

func (frameCodec) Parse(frame []byte) (string, []byte, error) { return "hello", frame, nil }

func (frameCodec) Build(_ string, payload []byte) ([]byte, error) { return payload, nil }

func (frameCodec) Frames() []seam.FrameType {
	return []seam.FrameType{
		{Kind: "hello", Name: "握手请求"},
		{Kind: "data", Name: "数据帧", Desc: "遥测"},
	}
}

// TestCodecsExposeFrames 协议声明的帧类型要透到接口上，页面才能列出 handler。
func TestCodecsExposeFrames(t *testing.T) {
	seam.RegisterCodec(frameCodec{})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &api.NorthTopicApi{}
	r.GET("/north/codecs", h.Codecs)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/north/codecs", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("状态码 %d", w.Code)
	}

	var resp struct {
		Data struct {
			Items []struct {
				Name   string `json:"name"`
				Frames []struct {
					Kind string `json:"kind"`
					Name string `json:"name"`
				} `json:"frames"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是 JSON: %v", err)
	}

	var found bool
	for _, it := range resp.Data.Items {
		if it.Name != "frame-test" {
			continue
		}
		found = true
		if len(it.Frames) != 2 || it.Frames[0].Kind != "hello" {
			t.Fatalf("帧类型没透出来: %+v", it.Frames)
		}
	}
	if !found {
		t.Fatalf("没找到测试协议，实际 %+v", resp.Data.Items)
	}

	// 通用协议不该有帧类型
	for _, it := range resp.Data.Items {
		if it.Name == "line" && len(it.Frames) != 0 {
			t.Fatalf("line 不该声明帧类型: %+v", it.Frames)
		}
	}
}

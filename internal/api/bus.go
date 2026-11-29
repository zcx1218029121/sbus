package api

import (
	"net/http"
	"time"

	"trcb/global"
	"trcb/internal/bus"
	"trcb/internal/domain"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// BusApi 局域协同总线。
type BusApi struct{}

// Peers 成员表。master 返回在线节点；slave 返回空。
func (a *BusApi) Peers(ctx *gin.Context) {
	if global.GVA_BUS == nil {
		response.OkWithData(gin.H{"role": string(bus.RoleStandalone), "peers": []bus.Peer{}}, ctx)
		return
	}
	response.OkWithData(gin.H{
		"role":  string(global.GVA_BUS.Role()),
		"peers": global.GVA_BUS.Peers(),
	}, ctx)
}

// WS 把一条 HTTP 连接升级成总线连接（仅 master）。
//
// slave 主动连进来，因此这里不校验来源 IP，鉴权靠 hello 里的共享密钥。
func (a *BusApi) WS(ctx *gin.Context) {
	if global.GVA_BUS == nil {
		ctx.Status(http.StatusNotFound)
		return
	}
	up, ok := global.GVA_BUS.(bus.Upgrader)
	if !ok {
		ctx.Status(http.StatusNotFound)
		return
	}
	if err := up.Upgrade(ctx.Writer, ctx.Request); err != nil {
		ctx.Status(http.StatusBadRequest)
	}
}

// Dispatch 让 master 向指定节点派发一步并等待结果。
//
// 这是总线"调度"能力的直接验证入口，将来 workflow 的 Router 会走同一条路径。
func (a *BusApi) Dispatch(ctx *gin.Context) {
	var req struct {
		To        string            `json:"to"`
		Script    string            `json:"script"`
		Params    map[string]string `json:"params"`
		TimeoutMS int64             `json:"timeoutMs"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	if req.To == "" || req.Script == "" {
		response.FailWithMessage("to 与 script 必填", ctx)
		return
	}

	h, ok := global.GVA_BUS.(*bus.Hub)
	if !ok {
		response.FailWithMessage("当前节点不是 master（或总线未启用）", ctx)
		return
	}

	rp, err := h.Call(ctx.Request.Context(), domain.NodeID(req.To),
		domain.DispatchPayload{Script: req.Script, Params: req.Params},
		time.Duration(req.TimeoutMS)*time.Millisecond)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(rp, ctx)
}

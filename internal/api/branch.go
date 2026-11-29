package api

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"trcb/global"
	"trcb/model"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// BranchApi 编排任务的外部入口。
//
// 现场任务原本只能由北向平台通过 MQTT 下发，联调与排障都得先搭 broker。
// 这里提供一个等价的 REST 入口：最终都走 BranchChannel.Exec，
// 与 MQTT 路径完全同一条链路。
type BranchApi struct{}

// CreateBranchReq 创建任务。
type CreateBranchReq struct {
	// Seq 任务唯一标识；留空自动生成
	Seq string `json:"seq"`
	// MaxRetry 单步最大重试次数
	MaxRetry uint `json:"maxRetry"`
	// Params 任务级入参（JSON 字符串）
	Params string `json:"params"`
	// Steps 按顺序执行；Index 取数组下标
	Steps []BranchStepReq `json:"steps"`
}

// BranchStepReq 一个步骤。
type BranchStepReq struct {
	// Des 目标：空/local 本地；node:S1 指定节点；model:smoke 按能力清单
	Des string `json:"des"`
	// Script Lua 脚本，按 resp.lua 契约返回
	Script string `json:"script"`
	// Params 步骤级入参（JSON 字符串）
	Params string `json:"params"`
}

// Create 下发一个编排任务。
func (a *BranchApi) Create(ctx *gin.Context) {
	var req CreateBranchReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	if len(req.Steps) == 0 {
		response.FailWithMessage("steps 不能为空", ctx)
		return
	}
	for i, s := range req.Steps {
		if s.Script == "" {
			response.FailWithMessage(fmt.Sprintf("第 %d 步缺少 script", i), ctx)
			return
		}
	}
	if global.BranchChannel == nil {
		response.FailWithMessage("分支通道未初始化", ctx)
		return
	}

	seq := req.Seq
	if seq == "" {
		seq = fmt.Sprintf("api-%d", time.Now().UnixNano())
	}

	mb := &model.MainBranch{
		Seq:      seq,
		MaxRetry: req.MaxRetry,
		Params:   req.Params,
	}
	for i, s := range req.Steps {
		mb.Branch = append(mb.Branch, &model.ForkBranch{
			Index:  uint(i),
			Des:    s.Des,
			Script: s.Script,
			Params: s.Params,
		})
	}

	// 与 MQTT 下发相同的注入点
	global.BranchChannel.Exec(mb)

	response.OkWithData(gin.H{"seq": seq, "steps": len(req.Steps)}, ctx)
}

// Get 查询任务状态与各步骤结果。
func (a *BranchApi) Get(ctx *gin.Context) {
	seq := ctx.Param("seq")
	if seq == "" {
		response.FailWithMessage("缺少 seq", ctx)
		return
	}
	if global.GVA_Branchdb == nil {
		response.FailWithMessage("分支库未初始化", ctx)
		return
	}

	var mb model.MainBranch
	if err := global.GVA_Branchdb.Preload("Branch").Where("seq = ?", seq).First(&mb).Error; err != nil {
		response.FailWithMessage("任务不存在: "+err.Error(), ctx)
		return
	}

	steps := make([]gin.H, 0, len(mb.Branch))
	for _, s := range mb.Branch {
		steps = append(steps, gin.H{
			"index":  s.Index,
			"des":    s.Des,
			"status": s.Status,
			"result": s.Result,
		})
	}

	response.OkWithData(gin.H{
		"seq":    mb.Seq,
		"stage":  mb.Stage,
		"done":   mb.Done,
		"code":   mb.Code,
		"retry":  mb.Retry,
		"params": mb.Params,
		"result": mb.Result,
		"steps":  steps,
	}, ctx)
}

// List 最近的编排任务，供看板展示。
func (a *BranchApi) List(ctx *gin.Context) {
	if global.GVA_Branchdb == nil {
		response.FailWithMessage("分支库未初始化", ctx)
		return
	}

	limit := 50
	if raw := ctx.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	q := global.GVA_Branchdb.Preload("Branch").Order("id desc").Limit(limit)

	// 按任务定义过滤：执行 Seq 形如 job-<任务名>-<时间戳>
	if job := strings.TrimSpace(ctx.Query("job")); job != "" {
		prefix := "job-" + escapeLike(job) + "-"
		// ESCAPE 只接受单个字符；SQL 字符串不做反斜杠转义，所以这里就是一个反斜杠
		q = q.Where(`seq LIKE ? ESCAPE '\'`, prefix+"%")
	}

	var runs []model.MainBranch
	if err := q.Find(&runs).Error; err != nil {
		response.FailWithMessage("查询任务失败: "+err.Error(), ctx)
		return
	}

	out := make([]gin.H, 0, len(runs))
	for _, r := range runs {
		steps := make([]gin.H, 0, len(r.Branch))
		crashed := 0
		for _, st := range r.Branch {
			if st.Status != 0 {
				crashed++
			}
			steps = append(steps, gin.H{
				"index":  st.Index,
				"des":    st.Des,
				"status": st.Status,
				"result": st.Result,
			})
		}
		out = append(out, gin.H{
			"seq":       r.Seq,
			"done":      r.Done,
			"code":      r.Code,
			"stage":     r.Stage,
			"retry":     r.Retry,
			"maxRetry":  r.MaxRetry,
			"crashed":   crashed,
			"total":     len(steps),
			"updatedAt": r.UpdatedAt,
			"steps":     steps,
		})
	}

	response.OkWithData(gin.H{"total": len(out), "items": out}, ctx)
}

// escapeLike 转义 LIKE 的通配符，避免任务名里的 _ 或 % 被当成模式。
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

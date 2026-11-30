package api

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"trcb/global"
	"trcb/internal/app/jobs"
	"trcb/model"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// JobApi 任务定义与手动触发。
//
// 任务定义独立于北向下发：调度器直接生成执行记录，由编排引擎推进。
type JobApi struct{}

// JobReq 新建/更新任务的请求体。
type JobReq struct {
	Name        string          `json:"name"`
	Steps       []model.JobStep `json:"steps"`
	Trigger     string          `json:"trigger"`
	IntervalSec int             `json:"intervalSec"`
	Cron        string          `json:"cron"`
	MaxRetry    uint            `json:"maxRetry"`
	Params      string          `json:"params"`
	Silent      bool            `json:"silent"`
	Enabled     bool            `json:"enabled"`
}

func toJob(req JobReq) (*model.Job, error) {
	// 原始树留存：编译会展开成跳转脚本，展开后无法还原嵌套结构
	source, err := json.Marshal(req.Steps)
	if err != nil {
		return nil, err
	}

	// 编译：动作渲染 + 条件/循环展开成跳转
	flat, err := jobs.Compile(req.Steps, req.Name)
	if err != nil {
		return nil, fmt.Errorf("步骤编译失败: %w", err)
	}

	raw, err := json.Marshal(flat)
	if err != nil {
		return nil, err
	}
	return &model.Job{
		Name:        req.Name,
		Steps:       string(raw),
		Source:      string(source),
		Trigger:     req.Trigger,
		IntervalSec: req.IntervalSec,
		Cron:        req.Cron,
		MaxRetry:    req.MaxRetry,
		Params:      req.Params,
		Silent:      req.Silent,
		Enabled:     req.Enabled,
	}, nil
}

func jobView(j model.Job) gin.H {
	// 优先返回原始步骤树（供编辑）；老数据没有 Source 时退回编译结果
	var steps []model.JobStep
	raw := j.Source
	if raw == "" {
		raw = j.Steps
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &steps)
	}
	return gin.H{
		"id":          j.ID,
		"name":        j.Name,
		"steps":       steps,
		"trigger":     j.Trigger,
		"intervalSec": j.IntervalSec,
		"cron":        j.Cron,
		"maxRetry":    j.MaxRetry,
		"params":      j.Params,
		"silent":      j.Silent,
		"enabled":     j.Enabled,
		"lastRunAt":   j.LastRunAt,
		"nextRunAt":   j.NextRunAt,
	}
}

func jobStore() (*jobs.Store, bool) {
	if global.GVA_JOBSTORE == nil {
		return nil, false
	}
	return global.GVA_JOBSTORE, true
}

// List 全部任务定义。
func (a *JobApi) List(ctx *gin.Context) {
	store, ok := jobStore()
	if !ok {
		response.FailWithMessage("任务调度未初始化", ctx)
		return
	}
	list, err := store.List()
	if err != nil {
		response.FailWithMessage("查询失败: "+err.Error(), ctx)
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, j := range list {
		out = append(out, jobView(j))
	}
	response.OkWithData(gin.H{"total": len(out), "items": out}, ctx)
}

// Get 单个任务。
func (a *JobApi) Get(ctx *gin.Context) {
	store, ok := jobStore()
	if !ok {
		response.FailWithMessage("任务调度未初始化", ctx)
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		response.FailWithMessage("id 无效", ctx)
		return
	}
	j, err := store.Get(uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(jobView(j), ctx)
}

// Create 新建任务。
func (a *JobApi) Create(ctx *gin.Context) {
	var req JobReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	store, ok := jobStore()
	if !ok {
		response.FailWithMessage("任务调度未初始化", ctx)
		return
	}
	if len(req.Steps) == 0 {
		response.FailWithMessage("至少需要一个步骤", ctx)
		return
	}

	j, err := toJob(req)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	if err := store.Save(j, time.Now()); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(jobView(*j), ctx)
}

// Update 更新任务。
func (a *JobApi) Update(ctx *gin.Context) {
	var req JobReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求体解析失败: "+err.Error(), ctx)
		return
	}
	store, ok := jobStore()
	if !ok {
		response.FailWithMessage("任务调度未初始化", ctx)
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		response.FailWithMessage("id 无效", ctx)
		return
	}
	old, err := store.Get(uint(id))
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	if len(req.Steps) == 0 {
		response.FailWithMessage("至少需要一个步骤", ctx)
		return
	}

	j, err := toJob(req)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	j.ID = old.ID
	j.LastRunAt = old.LastRunAt
	if err := store.Save(j, time.Now()); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(jobView(*j), ctx)
}

// Delete 删除任务（已产生的执行记录保留）。
func (a *JobApi) Delete(ctx *gin.Context) {
	store, ok := jobStore()
	if !ok {
		response.FailWithMessage("任务调度未初始化", ctx)
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		response.FailWithMessage("id 无效", ctx)
		return
	}
	if err := store.Delete(uint(id)); err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.Ok(ctx)
}

// Run 立即执行一次，不改变排期。
func (a *JobApi) Run(ctx *gin.Context) {
	if global.GVA_JOBSCHED == nil {
		response.FailWithMessage("任务调度未初始化", ctx)
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		response.FailWithMessage("id 无效", ctx)
		return
	}
	seq, err := global.GVA_JOBSCHED.TriggerNow(uint(id), time.Now())
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	response.OkWithData(gin.H{"seq": seq}, ctx)
}

// Templates 动作目录。前端的低手模式据此渲染表单。
func (a *JobApi) Templates(ctx *gin.Context) {
	response.OkWithData(gin.H{"items": jobs.StepTemplates()}, ctx)
}

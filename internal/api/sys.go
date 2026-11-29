package api

import (
	"trcb"
	"trcb/global"
	"trcb/internal/app/configcheck"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

type SysApi struct{}

func (s *SysApi) Model(ctx *gin.Context) {
	response.OkWithData(global.GVA_CONFIG.Model, ctx)
}

func (s *SysApi) Devices(ctx *gin.Context) {
	response.OkWithData(global.GVA_CONFIG.Devices, ctx)
}
func (s *SysApi) Protocols(ctx *gin.Context) {
	response.OkWithData(trcb.Supportprotocols(), ctx)
}
// Validate 校验当前物模型配置。只读：不修改配置，不影响运行时。
// 返回 configcheck.Report（errors / warnings / issues 明细）。
func (s *SysApi) Validate(ctx *gin.Context) {
	rep := configcheck.Validate(global.GVA_CONFIG, configcheck.Options{
		Protocols: trcb.Supportprotocols(),
	})
	response.OkWithData(rep, ctx)
}

func (s *SysApi) Params(ctx *gin.Context) {
	if params, err := global.GVA_PARAMS.GetParams(); err != nil {
		response.Fail(ctx)
	} else {
		response.OkWithData(params, ctx)
	}

}

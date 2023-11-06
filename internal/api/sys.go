package api

import (
	"trcb"
	"trcb/global"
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
func (s *SysApi) Params(ctx *gin.Context) {
	if params, err := global.GVA_PARAMS.GetParams(); err != nil {
		response.Fail(ctx)
	} else {
		response.OkWithData(params, ctx)
	}

}

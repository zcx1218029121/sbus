package api

import (
	"trcb"
	"trcb/global"
	"trcb/internal/vm"
	"trcb/request"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

type WriteApi struct{}

func (api *WriteApi) WriteApi(ctx *gin.Context) {
	wreq := &request.WriteReq{}
	err := ctx.BindJSON(&wreq)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	if dm, ok := global.GVA_DMS.Get(wreq.ID); !ok {
		response.FailWithMessage("not find "+wreq.ID, ctx)
	} else {
		resp, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: wreq.Points})
		if err != nil {
			response.FailWithMessage(err.Error(), ctx)
			return
		} else {
			response.OkWithData(resp, ctx)
		}
	}
}
func (api *WriteApi) FunApi(ctx *gin.Context) {
	req := &request.FunReq{}
	err := ctx.BindJSON(&req)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	fun := vm.NewFun(req.Payload, req.Path)
	err = fun.Do()
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}

	response.Ok(ctx)
}

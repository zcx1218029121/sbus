package api

import (
	"trcb"
	"trcb/global"
	"trcb/request"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

type WriteApi struct{}

func (api *WriteApi) WriteApi(ctx *gin.Context) {
	wreq := &request.WriteReq{}
	ctx.BindJSON(&wreq)
	if dm, ok := global.GVA_DMS.Get(wreq.ID); !ok {
		response.FailWithMessage("not find ", ctx)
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

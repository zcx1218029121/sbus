package api

import (
	"trcb"
	"trcb/global"
	"trcb/request"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

type ReadApi struct{}

// 读取一个
func (a *ReadApi) ReadOne(ctx *gin.Context) {
	id := ctx.Query("id")
	if vo, ok := global.GVA_STORE.Get(id); ok {
		response.OkWithData(vo, ctx)
	} else {
		response.FailWithMessage("not find'", ctx)
	}

}

// 读取点位
func (a *ReadApi) ReadAll(ctx *gin.Context) {
	response.OkWithData(global.GVA_STORE.All(), ctx)
}

// 手动采集 点位
func (a *ReadApi) Manual(ctx *gin.Context) {
	mreq := &request.ManualReadReq{}
	ctx.BindJSON(&mreq)
	if dm, ok := global.GVA_DMS.Get(mreq.ID); !ok {
		response.FailWithMessage("not find ", ctx)
	} else {
		if len(mreq.Points) == 0 {
			resp, err := dm.ReadAll()
			if err != nil {
				response.FailWithMessage(err.Error(), ctx)
				return
			} else {
				response.OkWithData(resp, ctx)
			}
		} else {
			resp, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Read, Points: mreq.Points})
			if err != nil {
				response.FailWithMessage(err.Error(), ctx)
				return
			} else {
				response.OkWithData(resp, ctx)
			}
		}

	}
}

package api

import (
	"trcb/global"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

type ReadApi struct{}

func (a *ReadApi) ReadOne(ctx *gin.Context) {
	id := ctx.Query("id")
	if vo, ok := global.GVA_STORE.Get(id); ok {
		response.OkWithData(vo, ctx)
	} else {
		response.FailWithMessage("not find'", ctx)
	}

}
func (a *ReadApi) ReadAll(ctx *gin.Context) {
	response.OkWithData(global.GVA_STORE.All(), ctx)
}

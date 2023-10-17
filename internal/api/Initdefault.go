package api

import (
	"sync"
	"trcb"
	"trcb/global"
	"trcb/request"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

type InitDefaultApi struct{}

// 手动初始化响应
func (api *InitDefaultApi) InitDefault(ctx *gin.Context) {
	input := &request.ManualInitReq{}
	err := ctx.BindJSON(&input)
	if err != nil {
		response.FailWithMessage(err.Error(), ctx)
		return
	}
	if input.Sync {
		response.OkWithData(&response.ManualInitResp{ID: initDefaultBatch(input.ID)}, ctx)
		return
	} else {
		go initDefaultBatch(input.ID)
		response.Ok(ctx)
		return
	}

}

// 因为多个物模型可能是一个驱动的,物模型如果多线程初始化可能有点问题
func initDefault(id []string) []string {
	if len(id) == 0 {
		for _, dm := range global.GVA_DMS.All() {
			dm.InitDefault()
		}
	} else {
		for _, v := range id {
			if dm, ok := global.GVA_DMS.Get(v); ok {
				dm.InitDefault()
			}
		}
	}
	return id
}

func initDefaultBatch(id []string) []string {
	var wg sync.WaitGroup
	if len(id) == 0 {
		for _, dm := range global.GVA_DMS.All() {
			wg.Add(1)
			go func(d trcb.DeviceModel) {
				d.InitDefault()
				wg.Done()
			}(dm)
		}
	} else {
		for _, v := range id {
			if dm, ok := global.GVA_DMS.Get(v); ok {
				wg.Add(1)
				go func(d trcb.DeviceModel) {
					d.InitDefault()
					wg.Done()
				}(dm)
			}
		}
	}
	wg.Wait()
	return id
}

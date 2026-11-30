package api

import (
	"trcb/global"
	"trcb/response"

	"github.com/gin-gonic/gin"
)

// NorthApi 北向连接层状态。
type NorthApi struct{}

// Stats 返回当前北向传输、队列深度与投递计数。
//
// 现场判断"北向是否通"看这里：failed 持续增长且 queued 不降，
// 说明对端不可达；dropped 增长说明对端长时间不可用。
func (a *NorthApi) Stats(ctx *gin.Context) {
	// 多应用之后没有单一网关：合计由装配层提供
	if global.NorthStats != nil {
		response.OkWithData(global.NorthStats(), ctx)
		return
	}

	gw := global.GetNorth()
	if gw == nil {
		response.OkWithData(gin.H{"enabled": false}, ctx)
		return
	}
	st := gw.Stats()
	response.OkWithData(gin.H{
		"enabled": true,
		"link":    st.Link,
		"state":   st.State,
		"queued":  st.Queued,
		"sent":    st.Sent,
		"failed":  st.Failed,
		"dropped": st.Dropped,
		"deduped": st.Deduped,
	}, ctx)
}

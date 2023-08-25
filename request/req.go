package request

import "trcb"

type WriteReq struct {
	// 写入请求
	ID string `json:"id"`
	// 写入点位
	Points []trcb.Point `json:"points"`
}

// 手动读取请求
type ManualReadReq struct {
	ID string `json:"id"`
	// 点位为空默认读取全部
	Points []trcb.Point `json:"points"`
}

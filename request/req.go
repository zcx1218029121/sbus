package request

import "trcb"

type WriteReq struct {
	// 写入请求
	ID string `json:"id"`
	// 写入点位
	Points []trcb.Point `json:"points"`
}

package response

// 手动初始化响应
type ManualInitResp struct {
	// 0 成功 1部分成功  2 全部失败
	Status int `json:"status"`
	// 初始化成功的id
	ID []string `json:"id"`
}

// 驱动状态响应
type DevResp struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State int32  `json:"state"`
}
type FunResponse struct {
	Code int            `json:"code"`
	Data map[string]any `json:"data"`
	Msg  string         `json:"msg"`
}

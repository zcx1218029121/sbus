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

//手动初始化 请求
type ManualInitReq struct {
	// 需要初始化的 数组编号 如果不传的话 就初始化所有
	ID []string `json:"id"`

	// 初始化请求的响应是否同步 如果为true http请求线程会被挂起直到成功
	Sync bool `json:"sync"`
}
type FunReq struct {
	Payload string            `json:"payload"`
	Path    string            `json:"path"`
	Params  map[string]string `json:"params"`
}

//登录
type LogIn struct {
	//用户名
	Name string `json:"name"`
	//密码
	Password string `json:"password"`
}
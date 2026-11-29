package initialize

import (
	"trcb"
	"trcb/global"
	"trcb/internal/branch"
)

// 创建北向通讯通道
//
// 外面统一套一层有界异步队列：
//   - 北向慢/不可达时不会拖住编排引擎
//   - 短暂断线期间数据先在队列里，恢复后按序补发
func BranchChannel() {
	var raw trcb.BranchChannel
	if global.GVA_CONFIG.BranchMannager.Type == 0 {
		raw = branch.NewMqttBranchChannel(global.GVA_CONFIG.Mqtt)
	} else {
		raw = branch.NewHttpBranchChannel(global.GVA_CONFIG.CallBack)
	}
	global.BranchChannel = branch.NewAsyncChannel(raw, 256)
}

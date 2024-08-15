package initialize

import (
	"trcb/global"
	"trcb/internal/branch"
)

// 创建北向通讯通道
func BranchChannel() {
	if global.GVA_CONFIG.BranchMannager.Type == 0 {
		global.BranchChannel = branch.NewMqttBranchChannel(global.GVA_CONFIG.Mqtt)
	} else {
		global.BranchChannel = branch.NewHttpBranchChannel(global.GVA_CONFIG.CallBack)
	}
}

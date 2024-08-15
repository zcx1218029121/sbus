package initialize

import (
	"trcb/global"
	"trcb/internal/branch"
)

func BranchChannel() {
	if global.GVA_CONFIG.BranchMannager.Type == 0 {
		global.BranchChannel = branch.NewMqttBranchChannel(global.GVA_CONFIG.Mqtt)
	} else {
		global.BranchChannel = branch.NewHttpBranchChannel(global.GVA_CONFIG.CallBack)
	}
}

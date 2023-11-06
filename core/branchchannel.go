package core

import (
	"trcb"
	"trcb/conf"
	"trcb/internal/branch"
)

func BuildBranchChannel(bf *conf.Config) trcb.BranchChannel {
	// 默认采用mqtt 通道
	if bf.BranchMannager.Type == 0 {
		if bf.Mqtt.Broker != "" {
			cli, err := Mqtt(bf.Mqtt)
			if err != nil {
				panic(err)
			}
			return branch.NewMqttBranchChannel(cli, bf.Mqtt.SendTopic, bf.Mqtt.ReceiveTopic)
		}
		return nil

	} else {
		return branch.NewHttpBranchChannel(bf.CallBack)
	}

}

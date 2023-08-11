package main

import (
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/logger"
	"trcb/tcp"

	// 注册扩展协议
	_ "trcb/g698"
	// 1376.2扩展协议
	_ "trcb/p13762"
	//645 扩展协议
	_ "trcb/p645"
	// modbus 扩展协议
	_ "trcb/mb"
)

func main() {
	_ = logger.Init(logger.Settings{
		Level:    "trace",
		Filename: "./data/gateway.log",
	})
	global.GVA_VP = core.Viper()
	global.Clients = Clients()
	dev, ok := global.Clients.Get("1")
	if ok {
		// json
		dev.Send(trcb.LogicFrame{Cmd: "read", PayLoad: "{\"id\": \"1\"}"})
	}

}
func Clients() tcp.Clients {
	cs := tcp.NewClients()
	for key, d := range global.GVA_CONFIG.Devices {
		println(d.Meta["p"])
		cli := tcp.NewClientWithProps(key, d.Meta["name"], d.Meta, tcp.ClientOptions{})
		trcb.UpgraderClinet(cli)
		err := cli.Connect(d.Address)
		if err != nil {
			logger.WithField("core", "Clients").Errorf("cli %s Connect error case %s", key, err.Error())
		}
		cs.Add(cli)
	}
	return cs

}

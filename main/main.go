package main

import (
	"encoding/json"
	"trcb"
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
	cli := tcp.NewClientWithProps("gs330", "gs330信号源1", map[string]string{"p": "gs330"}, tcp.ClientOptions{})
	trcb.UpgraderClinet(cli)
	cli.Connect("127.0.0.1:10089")
	for {
		resp := &trcb.Device{ID: "1", Points: []trcb.Point{}}
		data, err := json.Marshal(resp)
		if err != nil {
			logger.Error(err.Error())
		}
		err = cli.Send(trcb.LogicFrame{Cmd: "read", PayLoad: string(data)})
		if err != nil {
			logger.Error(err.Error())
		}
		f, err := cli.Read()
		if err != nil {
			logger.Error(err.Error())
		}
		logger.Info(f.PayLoad)
	}
}

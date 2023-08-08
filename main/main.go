package main

import (
	"encoding/json"
	"log"
	"trcb"
	"trcb/logger"
	"trcb/tcp"

	// 引入扩展协议包
	_ "trcb/p645"
)

func main() {
	_ = logger.Init(logger.Settings{
		Level:    "trace",
		Filename: "./data/gateway.log",
	})
	cli := tcp.NewClientWithProps("mock01", "mock", map[string]string{"p": "645"}, tcp.ClientOptions{})
	cli.SetUpgrade(trcb.GetUpgrader(cli.GetMeta()["p"]))
	cli.Connect("127.0.0.1:10089")
	for {
		resp := &trcb.Device{ID: "610100000000", Points: []trcb.Point{
			{ID: "00010000", Type: trcb.FLOAT64},
		}}
		data, err := json.Marshal(resp)
		if err != nil {
			log.Print(err.Error())
		}
		err = cli.Send(trcb.LogicFrame{Cmd: "read", PayLoad: string(data)})
		if err != nil {
			log.Print(err.Error())
		}
		f, err := cli.Read()
		if err != nil {
			log.Print(err.Error())
		}
		println(f.PayLoad)
	}
}

// 创建本地与下行设备通讯的tcp服务

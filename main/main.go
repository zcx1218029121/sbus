package main

import (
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
		f, err := cli.Read()
		if err != nil {
			log.Print(err.Error())
		}
		println(f.PayLoad)
	}
}

// 创建本地与下行设备通讯的tcp服务

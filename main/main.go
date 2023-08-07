package main

import (
	"fmt"
	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/link"
)

func main() {
	//意料外错误处理
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("Recovered from panic:", r)
		}
	}()
	//加载配置文件
	global.GVA_VP = core.Viper()
	//加载日志
	global.GVA_LOG = core.Zap()
	//初始化本地和下行设备通讯的tcp服务
	tcpServer()
}

// 创建本地与下行设备通讯的tcp服务
func tcpServer() {
	defaultServer := &link.DefaultServer{Port: global.GVA_CONFIG.Local.Port, Options: &link.ServerOptions{
		LoginWait: trcb.DefaultLoginWait,
		ReadWait:  trcb.DefaultReadWait,
		WriteWait: trcb.DefaultWriteWait,
	}}
	global.LOCAL_TCP_MASTER = defaultServer
	err := defaultServer.Start()
	if err != nil {
		panic("创建本地与下行设备通讯的tcp服务错误：" + err.Error())
	}
}

package main

import (
	"fmt"
	"trcb/core"
	"trcb/global"

	// 引入扩展协议包
	_ "trcb/p645"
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
	tcpServer()
}

// 创建本地与下行设备通讯的tcp服务
func tcpServer() {

}

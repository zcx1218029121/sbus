package trcb

import "net"

var upgraders = make(map[string]Upgrade)

// 注册协议升级器
func Registration(name string, up Upgrade) {
	upgraders[name] = up
}

// 协议升级器
func Upgrader(conn net.Conn, name string) Conn {
	if up, ok := upgraders[name]; !ok {
		panic("不支持的协议")
	} else {
		return up(conn)
	}
}
func GetUpgrader(name string) Upgrade {
	return upgraders[name]
}

package trcb

import (
	"errors"
	"net"
)

var upgraders = make(map[string]Upgrade)

// 注册协议升级器
func Registration(name string, up Upgrade) {
	upgraders[name] = up
}

// 协议升级器
func Upgrader(conn net.Conn, name string, meta Meta) Conn {
	if up, ok := upgraders[name]; !ok {
		panic("不支持的协议")
	} else {
		return up(conn, meta)
	}
}
func GetUpgrader(name string) Upgrade {
	return upgraders[name]
}
func UpgraderClinet(cli Client) error {
	p, ok := cli.GetMeta()["p"]
	if !ok {
		return errors.New("不支持的协议")
	}
	up := GetUpgrader(p)
	if up == nil {
		return errors.New("不支持的协议")
	}
	cli.SetUpgrade(up)

	return nil
}

package trcb

import (
	"context"
	"net"
	"time"
)

const (
	DefaultReadWait  = time.Second * 3
	DefaultWriteWait = time.Second * 10
	DefaultLoginWait = time.Second * 10
	DefaultHeartbeat = time.Second * 55
)

// 连接元数据
type Meta map[string]string

// 逻辑报文
type LogicFrame struct{}

//连接升级
type ConnWapper interface {
	net.Conn
	ReadFrame() (LogicFrame, error)
	WriteFrame(LogicFrame) error
	WriteAndRead(wf LogicFrame) (LogicFrame, error)
	Flush() error
	// 异步通讯的时候启动这个方法  串口透传的话 目前项目可能不需要
	Readloop(lst MessageListener) error
	// 关闭连接 同时关闭 Readloop
	Close() error
}

// tcp 服务接口
type Server interface {
	SetAcceptor(Acceptor)
	SetMessageListener(MessageListener)
	SetConnWapperMap(ConnWapperMap)
	GetConnWapperMap() ConnWapperMap
	Start() error
	// 异步发送
	Push(string, LogicFrame) error
	// 同步发送
	PushAndRead(LogicFrame) (LogicFrame, error)
	Shutdown(context.Context) error
	IsRuning() bool
}
type Acceptor interface {
	Accept(net.Conn, time.Duration) (string, Meta, error)
}
type MessageListener interface {
	Receive(ConnWapper, []byte)
}

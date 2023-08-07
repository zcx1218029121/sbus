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

// LogicFrame 逻辑报文
type LogicFrame struct {
	Cmd string // set  event report
	// xx xxx xx //x

}

// MessageListener
type MessageListener interface {
	Receive(ConnWrapper, []byte)
}

type Server interface {
	SetAcceptor(Acceptor)
	SetMessageListener(MessageListener)
	SetConnWrapperMap(ConnWrapperMap)
	GetConnWrapperMap() ConnWrapperMap
	Start() error
	// Push 异步发送
	Push(string, LogicFrame) error
	// PushAndRead 同步发送
	PushAndRead(string, LogicFrame) (LogicFrame, error)
	Shutdown(context.Context) error
	Running() bool
}

// ConnWrapper 连接升级  conn继承此类
type ConnWrapper interface {
	ReadFrame() (LogicFrame, error)
	WriteFrame(LogicFrame) error
	WriteAndRead(wf LogicFrame) (LogicFrame, error)
	Flush() error
	// ReadLoop Read loop  串口透传的话 目前项目可能不需要
	ReadLoop(lst MessageListener) error
	// Close 关闭连接 同时关闭 ReadLoop
	Close() error
}

// Acceptor 处理连接
type Acceptor interface {
	Accept(net.Conn, time.Duration) (string, ConnClient, error)
}

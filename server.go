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

type Meta map[string]string

type Service interface {
	ServiceID() string
	ServiceName() string
	GetMeta() map[string]string
}

// LogicFrame 逻辑报文
type LogicFrame struct {
	Cmd     string // set  event report
	PayLoad string
}

// MessageListener
type MessageListener interface {
	Receive(Conn, []byte)
}

type Server interface {
	Service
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

	GetMeta() map[string]string
}

// ConnWrapper 连接升级  conn继承此类
type Conn interface {
	net.Conn
	// 读取解析过的协议Frame
	ReadFrame() (LogicFrame, error)
	// 写入协议frame
	WriteFrame(LogicFrame) error
	// 写入并读取协议Frame
	WriteAndRead(LogicFrame) (LogicFrame, error)
	//flush
	Flush() error
	// ReadLoop Read loop
	ReadLoop(lst MessageListener) error
	// Close 关闭连接 同时关闭 ReadLoop
	Close() error
}

// Acceptor 处理连接
type Acceptor interface {
	Accept(net.Conn, time.Duration) (string, Meta, error)
}
type Client interface {
	Service
	SetUpgrade(Upgrade)
	// connect to server
	Connect(string) error
	// SetDialer 设置拨号处理器
	SetDialer(Dialer)
	// 写入协议Frame
	Send(LogicFrame) error
	// 读取协议Frame
	Read() (LogicFrame, error)
	// Close 关闭
	Close()
	// 关闭连接
	Shutdown()
}
type Dialer interface {
	DialAndHandshake(DialerContext) (net.Conn, error)
}
type DialerContext struct {
	Id      string
	Name    string
	Address string
	Timeout time.Duration
}

// 连接升级器和客户端是一一绑定的
// 把原始tcp 升级成协议转换连接
type Upgrade func(rawConn net.Conn) Conn

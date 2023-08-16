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
const (
	Read  Cmd = "read"
	Fun   Cmd = "fun"
	Write Cmd = "write"
)

type Cmd string

type Meta map[string]string

type Service interface {
	ServiceID() string
	ServiceName() string
	GetMeta() map[string]string
}

// LogicFrame 逻辑报文
type LogicFrame struct {
	Cmd     Cmd // set  event report
	PayLoad string
	Points  []Point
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

// 连接器处理
type Conn interface {
	net.Conn
	// 读取解析过的协议Frame
	ReadFrame() (Frame, error)
	// 写入协议frame
	WriteFrame([]byte) error
	//flush
	Flush() error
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
	Send([]byte) error
	Read() (Frame, error)
	// Close 关闭
	Close()
	// 关闭连接
	Shutdown()
	// 有些地方的拆包需要 需要特殊处理
	ReadRaw(raw []byte) error
}

// 拨号器
type Dialer interface {
	DialAndHandshake(DialerContext) (net.Conn, error)
}

// 拨号上下文
type DialerContext struct {
	Id      string
	Name    string
	Address string
	Timeout time.Duration
}
type Upgrade func(rawConn net.Conn, meta Meta) Conn

// 设备采集vo
type Point struct {
	// 点位id
	ID      string `json:"id"`
	Symbol  string `json:"symbol"`
	Address string `json:"address"`
	// 北向服务获取的点位 名称
	Name string `json:"name"`
	// 数据类型
	Type Type `json:"type"`
	// str 的值
	StrValue string `json:"strValue"`

	// 数值采集值
	Value float64 `json:"value"`
	// 采集数据的倍率
	Rate float64 `json:"rate"`
}

type Model struct {
	ID       string  `json:"id"`
	Interval int     `json:"interval"`
	Name     string  `json:"name"`
	Points   []Point `json:"points"`
}
type Type string

const (
	Uword   = "uword"
	Word    = "ord"
	FLOAT64 = "float64"
	STRING  = "string"
)

// 驱动
type Device interface {
	Push(*LogicFrame) (*LogicFrame, error)
}
type Frame interface {
	SetPayload([]byte)
	GetPayload() []byte
}

// 设备模型的抽象
type DeviceModel interface {
	Device
	//启动循环读取
	ReadLoop() error
	// 写入控制命令
	Write(*LogicFrame) (*LogicFrame, error)
}

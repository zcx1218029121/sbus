package trcb

import (
	"bufio"
	"context"
	"net"
	"time"
	"trcb/model"

	"github.com/gin-gonic/gin"
	"github.com/jinzhu/copier"
	"github.com/tarm/serial"
)

const (
	// 避免反应慢导致的bug
	DefaultReadWait  = time.Second * 6
	DefaultWriteWait = time.Second * 10
	DefaultLoginWait = time.Second * 3
	DefaultHeartbeat = time.Second * 55
	// 毫秒
	DefaultDelay = 200
)
const (
	Read  Cmd = "read"
	Fun   Cmd = "fun"
	Write Cmd = "write"
)

type Act uint8

const (
	CanRead Act = iota
	CanWrite
	CanReadWrite
)

type Cmd string

type Meta map[string]string

type Service interface {
	ServiceID() string
	ServiceName() string
	GetMeta() map[string]string
}

// 用于设置一个状态监听器，将连接断开的事件上报给业务层，让业务层可以实现一些逻辑处理。
type StateListener interface {
	Disconnect(channId string) error
}

// Tcp
type Server interface {
	Service
	SetAcceptor(Acceptor)
	//SetMessageListener 设置上行消息监听器
	SetMessageListener(MessageListener)
	//SetStateListener 设置连接状态监听服务
	SetStateListener(StateListener)
	// SetReadWait 设置读超时
	SetReadWait(time.Duration)
	// SetChannelMap 设置Channel管理服务
	SetChannelMap(ChannelMap)
	GetChannelMap() ChannelMap
	// Start 用于在内部实现网络端口的监听和接收连接，
	// 并完成一个Channel的初始化过程。
	Start() error
	// Push 消息到指定的Channel中
	//  string channelID
	//  []byte 序列化之后的消息数据
	Push(string, []byte) error
	// Shutdown 服务下线，关闭连接
	Shutdown(context.Context) error
	IsRuning() bool
}

// LogicFrame 逻辑报文
type LogicFrame struct {
	Cmd     Cmd
	Meta    Meta
	PayLoad string
	Points  []Point
}

func NewWriteLogicFrame(Meta Meta, PayLoad string, Points []Point) *LogicFrame {
	return &LogicFrame{Cmd: Write, PayLoad: PayLoad, Points: Points}
}
func NewReadLogicFrame(Meta Meta, PayLoad string, Points []Point) *LogicFrame {
	return &LogicFrame{Cmd: Read, PayLoad: PayLoad, Points: Points}
}

type MessageListener interface {
	Receive(Conn, []byte)
}

type SocCheck struct {
	Sid uint16
	Soc uint16
	//电池在位情况
	BatteryInPlace uint16
	//充电状态 0 1
	ChargingState uint16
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
	GetRd() *bufio.Reader
}

type DeviceModels interface {
	Add(dm DeviceModel)
	Remove(id string)
	Get(id string) (dm DeviceModel, ok bool)
	All() []DeviceModel
}

// Acceptor 处理连接
type Acceptor interface {
	Accept(net.Conn, time.Duration) (string, Meta, error)
}
type Client interface {
	SetUpgrade(Upgrade)
	// connect to server
	Connect(DialerContext) error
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
	GetState() int32
	SendAndRead([]byte, int64) (Frame, error)

	GetConn() Conn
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
	Delay   int64
	Rtu     serial.Config
}
type Upgrade func(rawConn net.Conn, meta Meta) Conn

// 设备采集vo
type Point struct {
	Meta Meta `json:"meta"`
	// 点位id
	ID      string `json:"id"`
	Symbol  string `json:"symbol"`
	Address string `json:"address"`
	// 北向服务获取的点位 名称
	Name string `json:"name"`
	// 数据类型
	Type Type `json:"type"`

	Code uint `json:"code"`

	// str 的值
	StrValue string `json:"strValue" copier:"-"`
	// 数值采集值
	Value float64 `json:"value" copier:"-"`
	// 采集数据的倍率
	Rate float64 `json:"rate"`
	Act  Act     `json:"act"`
	Max  float64 `json:"max"`
	Min  float64 `json:"min"`
	Step float64 `json:"step"`
	// 是否跳过初始化 因为0 值依然是有效值 如果需要初始化0值的话 请配置 Must = true
	Must    bool    `json:"ms"`
	Default float64 `json:"default"`
	Des     string  `json:"des"`
	// Ca / Per 参与 JSON：配置编辑器需要读写计算点表达式。
	// 上报路径不经过 trcb.Point（走 model.PArrys），因此不影响 MQTT 报文。
	Ca  string `json:"ca"`
	Per string `json:"per"`
	// 点位采集间隔 优先级 点位>配置>默认 默认指为 200ms
	Interval uint16 `json:"interval"`

	Er bool `json:"er"`
}
type Model struct {
	// 驱动id
	Device   string  `json:"device"`
	Meta     Meta    `json:"meta"`
	ID       string  `json:"id"`
	Interval int     `json:"interval"`
	Name     string  `json:"name"`
	Status   int32   `json:"status"`
	Points   []Point `json:"points"`
	// 启动主动上报
	EnableReport bool `json:"EnableReport"`
}

type Type uint

// 驱动
type Device interface {
	// 获取驱动id
	ID() string
	// 获取数据推送
	Push(*LogicFrame) (*LogicFrame, error)
	// 获取驱动状态
	GetState() int32
	Close()
	SetInterval(uint64)
}
type Frame interface {
	SetPayload([]byte)
	GetPayload() []byte
}
type BranchChannel interface {
	// 下发
	Exec(mb *model.MainBranch)
	// 通知执行步骤
	Notice(payload []byte) error
	//  通道
	ReciveChan() chan *model.MainBranch
	// 挂载到http
	Mount(ctx *gin.Context)

	Publish(any) error
}
type App interface {
	// 定时上报
	Report(*LogicFrame) error
	// 下发数据 到Logic
	ReciveChan() chan *LogicFrame
}

// 设备模型的抽象
type DeviceModel interface {
	Service
	Device
	//启动循环读取
	ReadLoop() error
	// 写入控制命令
	Write(*LogicFrame) (*LogicFrame, error)
	ReadAll() (*LogicFrame, error)
	InitDefault()
	Shutdown() error
}

const (
	Uint16 Type = iota
	Int16
	Int32
	Uint32
	Float32
	Float64
	Int64
	Uint64
	Uint8
	Int8
	// Hex 数据类型  长度请在 meta 中配置
	Hex
	// 特殊处理 string 长度请在 meta 中配置
	Str
	// 16 hex Arry
	Arry
	// json Arry
	JsonArry
)

// Agent 发送方 也就是从那个通道来的
type Agent interface {
	//通道id
	ID() string
	Push([]byte) error
	// 附加的元数据
	GetMeta() Meta
}
type Channel interface {
	Conn
	Agent
	Readloop(lst MessageListener) error
	SetWriteWait(time.Duration)
	SetReadWait(time.Duration)
}

func CopyWithValue(toValue Point, fromValue Point, value float64) {
	copier.Copy(&toValue, fromValue)
	toValue.Value = value
}

func CopyWithStrValue(toValue Point, fromValue Point, str string) {
	copier.Copy(&toValue, fromValue)
	toValue.StrValue = str
}

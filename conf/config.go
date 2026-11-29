package conf

import "trcb"

// Config 全局配置文件
type Config struct {
	Lua string

	// master
	Master   string
	InitMode int
	// http 相关配置
	Local Local
	Mqtt  Mqtt
	// 全局配置
	Devices map[string]Device
	// 设备模型
	Model map[string]trcb.Model
	// 分支管理器 默认采用mqtt 分支管理器
	BranchMannager BranchMannager
	// 登录认证
	Auth Auth
	// 北向连接层
	North North
	// 局域内多机协同总线
	Bus      Bus
	CallBack string
	PostPath string
	// 需要全量上送的
	Full Full
}
type Full struct {
	Model    []string
	Interval uint
}

// North 北向连接层配置。
//
// 原来散在 [BranchMannager] Type、顶层 CallBack 与 [Mqtt] 里；
// 现在收敛成一个结构，存库并支持页面修改。
type North struct {
	// Type 传输：http / mqtt
	Type string `json:"type"`
	// CallBack HTTP 回调地址
	CallBack string `json:"callBack"`

	// TCP 裸连接
	TCPAddr string `json:"tcpAddr"`
	// TCPCodec 解析协议名（line / len4 / 自行注册的）
	TCPCodec string `json:"tcpCodec"`

	// MQTT
	Broker       string `json:"broker"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	ReportTopic  string `json:"reportTopic"`
	SendTopic    string `json:"sendTopic"`
	ReceiveTopic string `json:"receiveTopic"`
	ClientID     string `json:"clientId"`
}

// Auth 控制台登录。
//
// 只要 Username 与 Password 都非空，认证就生效并作用于 /api 下的接口
// （login / logout / me / bus-ws / fun 除外）。两者都留空则不启用，
// 与旧版本行为一致。
type Auth struct {
	Username string
	Password string
	// SessionHours 会话有效期（小时），默认 12
	SessionHours int
}

// Bus 局域内多机协同。
//
// 拓扑固定为 master / slave：master 跑编排、派发步骤、汇总数据并统一北向；
// slave 只做南向，主动出站连 master，不监听任何端口（不使用 Listen）。
type Bus struct {
	// Role: master / slave / standalone（默认 standalone，保持旧行为）
	Role string `json:"role"`
	// NodeID 节点标识，默认取 local.Number
	NodeID string `json:"nodeId"`
	// MasterAddr slave 要连的 master，如 192.168.1.10:9999（复用 HTTP 端口）
	MasterAddr string `json:"masterAddr"`
	// Secret 总线内共享密钥
	Secret string `json:"secret"`
	// HeartbeatSec 心跳周期，默认 5
	HeartbeatSec int `json:"heartbeatSec"`
	// TelemetrySec slave 上报采集数据的周期，默认 1
	TelemetrySec int `json:"telemetrySec"`
	// OfflineQueue slave 断线期间暂存的采集快照条数上限，默认 256。
	// 超限丢弃最旧的（保最新），丢弃计数会写日志。
	OfflineQueue int `json:"offlineQueue"`
}

type BranchMannager struct {
	Type uint
	// 挂载地址
	Mount string
	// call Back地址
}

// Local 本地tcp端口及标识信息
type Local struct {
	Accouts map[string]string
	LogFile string
	//端口
	Port string
	//项目名称
	Name string
	//版本信息
	Version string
	Log     string
	//柜编号
	Number string
	//电池检查 0 不开启  1 开启
	CheckType int

	// 分支执行的超时时间
	TimeOut int
}
type Device struct {
	// tcp 地址
	Address string
	Rtu     Rtu
	// 驱动解析协议
	P string
	// 串口延迟
	Delay   uint64
	TimeOut uint64
}
type Rtu struct {
	Name     string
	Baud     int
	Size     byte
	Parity   string
	StopBits byte
}
type Mqtt struct {
	Client       string
	Broker       string
	Username     string
	Password     string
	SendTopic    string
	TimeOut      uint8
	SendTime     uint8
	ReceiveTopic string
	ReportTopic  string
	Interval     uint
	PInterval    uint
}

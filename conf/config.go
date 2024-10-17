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
	CallBack       string
	PostPath       string
	// 需要全量上送的
	Full Full
}
type Full struct {
	Model    []string
	Interval uint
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

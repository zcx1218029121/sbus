// Package config 是物模型配置的持久化层：数据库是唯一权威源。
//
// 迁移策略（可回滚）：
//   - 首次启动时，若库为空，则把 config.toml 里的 [Devices] / [Model]
//     一次性播种进库，并记录播种时间。
//   - 之后运行时只读库。config.toml 退化为"进程级配置"（端口、MQTT、日志）
//     以及首次播种的数据来源。
//
// 这样做的原因：viper 不支持写回 TOML，而配置编辑器需要可靠的写路径。
// 现有 SQLite + gorm 已具备条件，不必引入新依赖。
package config

import "time"

// Channel 一个物理通道（串口或网口），对应原配置的 [Devices]。
type Channel struct {
	ID       string `gorm:"primaryKey;size:32"`
	Name     string `gorm:"size:64"`
	Protocol string `gorm:"size:32;index"` // modbus / modbus-tcp / modbus-ASCII / 645
	Address  string `gorm:"size:128"`      // tcp 地址

	// 串口参数
	RtuName  string `gorm:"size:128"`
	Baud     int
	DataBits int
	Parity   string `gorm:"size:8"`
	StopBits int

	// 调度参数
	DelayMs  uint64
	TimeoutS uint64

	Enabled bool `gorm:"index"`
	Sort    int

	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName 固定表名，避免重命名结构体时改表。
func (Channel) TableName() string { return "cfg_channels" }

// DeviceModel 物模型，对应原配置的 [Model]。
type DeviceModel struct {
	ID        string `gorm:"primaryKey;size:64"`
	Name      string `gorm:"size:128"`
	ChannelID string `gorm:"size:32;index"`
	// Meta 原样保存为 JSON（map[string]string）
	Meta string `gorm:"type:text"`

	Interval     int // 采集间隔（毫秒）
	EnableReport bool
	Enabled      bool `gorm:"index"`
	Sort         int

	CreatedAt time.Time
	UpdatedAt time.Time
}

func (DeviceModel) TableName() string { return "cfg_models" }

// Point 点位，对应原配置 Model.Points[]。
type Point struct {
	// Seq 代理主键，仅用于排序与稳定引用
	Seq uint `gorm:"primaryKey;autoIncrement"`

	// ModelID + PointID 是业务唯一键，但**不设数据库唯一约束**：
	// 历史配置里已经存在重复点位 ID（见 configcheck 的 PT002），
	// 迁移阶段若加约束会导致设备起不来。唯一性由写接口与配置校验器保证，
	// 播种时把重复项作为告警上报。
	ModelID string `gorm:"size:64;index"`
	PointID string `gorm:"size:64;index"`

	Symbol  string `gorm:"size:64"`
	Address string `gorm:"size:128"`
	Name    string `gorm:"size:128"`
	Des     string `gorm:"size:255"`

	// Type 与 trcb.Type 一致（0-13）
	Type uint
	Rate float64
	// Act 与 trcb.Act 一致（0 只读 / 1 只写 / 2 读写）
	Act uint8

	Max     float64
	Min     float64
	Step    float64
	Default float64

	// Ca 计算点表达式（Lua 片段）
	Ca  string `gorm:"type:text"`
	Per string `gorm:"type:text"`

	Interval uint16
	Must     bool
	Er       bool

	// Meta 原样保存为 JSON（map[string]string）
	Meta string `gorm:"type:text"`

	Sort int

	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Point) TableName() string { return "cfg_points" }

// MetaKV 配置层的键值元数据（播种版本、迁移时间等）。
type MetaKV struct {
	Key   string `gorm:"primaryKey;size:64"`
	Value string `gorm:"type:text"`
}

func (MetaKV) TableName() string { return "cfg_meta" }

const (
	// metaSeededAt 播种完成时间（RFC3339）
	metaSeededAt = "seeded_at"
	// metaSchemaVersion 表结构版本，便于将来迁移
	metaSchemaVersion = "schema_version"
)

// BusConfig 局域协同配置。单行表，ID 固定为 1。
//
// 原来只能改 config.toml 再重启；现在数据库是权威源，页面改完即时生效。
type BusConfig struct {
	ID           uint `gorm:"primaryKey"`
	Role         string
	NodeID       string
	MasterAddr   string
	Secret       string
	HeartbeatSec int
	TelemetrySec int
	OfflineQueue int
	UpdatedAt    time.Time
}

func (BusConfig) TableName() string { return "cfg_bus" }

// NorthConfig 北向连接层配置。单行表，ID 固定为 1。
type NorthConfig struct {
	ID   uint `gorm:"primaryKey"`
	Type string
	// TCPAddr 裸 TCP 对端地址，如 192.168.1.10:9000
	TCPAddr string
	// TCPCodec 解析协议名
	TCPCodec     string
	CallBack     string
	Broker       string
	Username     string
	Password     string
	ReportTopic  string
	SendTopic    string
	ReceiveTopic string
	ClientID     string
	UpdatedAt    time.Time
}

func (NorthConfig) TableName() string { return "cfg_north" }

// 北向适配方向。
const (
	TopicIn  = "in"  // 平台下发 → 标准报文
	TopicOut = "out" // 标准报文 → 平台格式
)

// NorthTopic 一条北向主题适配规则。
//
// 平台各有各的主题与报文格式；这里把「主题 + 转换脚本」注册进库，
// 新平台只需加一条规则，不用改代码、不用重启。
type NorthTopic struct {
	ID uint `gorm:"primaryKey"`
	// Direction in / out
	Direction string `gorm:"size:8;index"`
	// Channel 规则归属的通道名。空表示对所有通道生效。
	//
	// 平台之间报文格式往往不同，所以规则要能按通道分开；
	// 只接一个平台时留空即可。
	Channel string `gorm:"size:64;index"`
	// Topic 主题；out 方向留空表示"所有出站消息都用这条规则"
	Topic string `gorm:"size:255"`
	// Script Lua 转换脚本
	Script string `gorm:"type:text"`
	// Note 备注，给人看的
	Note string `gorm:"size:255"`
	// Enabled 是否启用
	Enabled   bool
	UpdatedAt time.Time
}

func (NorthTopic) TableName() string { return "cfg_north_topic" }

// ReportConfig 北向上报节奏与范围。单行表，ID 固定为 1。
type ReportConfig struct {
	ID uint `gorm:"primaryKey"`
	// FullIntervalSec 全量上报间隔（秒）
	FullIntervalSec uint
	// FullModels JSON 数组，需要全量上报的模型 ID
	FullModels string `gorm:"type:text"`
	// ChangeIntervalSec 变化上报间隔（秒）
	ChangeIntervalSec uint
	// Script 上报报文组装脚本
	Script    string `gorm:"type:text"`
	UpdatedAt time.Time
}

func (ReportConfig) TableName() string { return "cfg_report" }

// NorthChannel 一个北向上报通道（一个平台）。
//
// 同时上报多个平台时，每个平台一条记录：各自的传输、地址、主题、
// 以及各自的入站规则（NorthTopic.Channel 指向它）。
type NorthChannel struct {
	ID uint `gorm:"primaryKey"`
	// Name 通道名，规则与日志里用它标识
	Name string `gorm:"size:64;uniqueIndex"`
	// Enabled 是否启用
	Enabled bool

	Type     string
	TCPAddr  string
	TCPCodec string
	CallBack string

	Broker       string
	Username     string
	Password     string
	ReportTopic  string
	SendTopic    string
	ReceiveTopic string
	ClientID     string

	// ReportScript 本通道的上报报文组装脚本。
	//
	// 每个平台要的报文形状不同，所以组装归通道：一条通道 + 一段脚本
	// 就是对接一个平台的完整"应用"。留空则用全局脚本（旧行为）。
	ReportScript string `gorm:"type:text"`
	// ReportIntervalSec 本通道的自动上报间隔（秒）。
	//
	// 上报是"这条通道自己的定时捞取脚本"：间隔 + 脚本 = 这个 app 的上报行为。
	// 0 表示不自动上报（只响应主站召唤，如 IEC104 装置侧）。
	ReportIntervalSec uint

	UpdatedAt time.Time
}

func (NorthChannel) TableName() string { return "cfg_north_channel" }

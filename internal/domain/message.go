package domain

import (
	"encoding/json"
	"time"
)

// NodeID 节点标识。沿用设备编号 [local] Number。
type NodeID string

// Kind 消息的语义操作码。
//
// 这是"逻辑协议"的全部：一条消息是什么语义、谁发给谁、要做什麼。
// 怎么编码成字节（JSON / MQTT payload / 将来分帧）属于"二进制协议"，
// 由 transport 决定，Message 本身不掺和。
type Kind string

const (
	// ---- 北向 ----
	KindTelemetry Kind = "telemetry" // 采集数据上送
	KindCommand   Kind = "command"   // 北向下发指令
	KindAck       Kind = "ack"       // 回执
	KindLog       Kind = "log"

	// ---- 总线 ----
	KindHello     Kind = "hello"     // 节点加入
	KindInventory Kind = "inventory" // 能力清单
	KindHeartbeat Kind = "heartbeat" // 存活
	KindDispatch  Kind = "dispatch"  // 步骤派发
	KindResult    Kind = "result"    // 步骤结果
	KindEvent     Kind = "event"     // 扩展
)

// Message 是总线上唯一的消息类型，北向与节点间通信共用。
type Message struct {
	Kind Kind   `json:"kind"`
	From NodeID `json:"from,omitempty"`
	// To 为空表示广播，或北向平台。
	To NodeID `json:"to,omitempty"`
	// Topic 是语义主题，不是物理主题；物理主题由 transport 映射。
	Topic string `json:"topic,omitempty"`
	// Key 幂等键。为空表示不做去重。
	Key string `json:"key,omitempty"`
	// CorrID 把 dispatch 和它的 result 配对。
	CorrID string `json:"corrId,omitempty"`

	At      time.Time         `json:"at"`
	Payload json.RawMessage   `json:"payload,omitempty"`
	Meta    map[string]string `json:"meta,omitempty"`
}

// ---- 各 Kind 的 Payload ----

// HelloPayload 节点加入请求。
type HelloPayload struct {
	NodeID  NodeID `json:"nodeId"`
	Role    string `json:"role"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	// Secret 总线内共享密钥。用常量时间比较校验。
	Secret string `json:"secret,omitempty"`
}

// HelloAckPayload 加入结果。
type HelloAckPayload struct {
	OK           bool   `json:"ok"`
	Msg          string `json:"msg,omitempty"`
	HeartbeatSec int    `json:"heartbeatSec,omitempty"`
}

// InventoryItem 一项能力：本节点持有哪些模型。
type InventoryItem struct {
	ModelID string `json:"modelId"`
	Name    string `json:"name,omitempty"`
	Points  int    `json:"points"`
	Enabled bool   `json:"enabled"`
}

// InventoryPayload 能力清单。
type InventoryPayload struct {
	Items []InventoryItem `json:"items"`
}

// HeartbeatPayload 存活与负载。
type HeartbeatPayload struct {
	UptimeSec int `json:"uptimeSec"`
	QueueLen  int `json:"queueLen"`
	Offline   int `json:"offline"` // 采集异常的点位数
}

// DispatchPayload master 派发的一步。
type DispatchPayload struct {
	// Script 要执行的 Lua 片段
	Script string `json:"script"`
	// Params 传给脚本的入参
	Params map[string]string `json:"params,omitempty"`
	// DeadlineMS 相对超时（毫秒）。<=0 表示用节点默认。
	DeadlineMS int64 `json:"deadlineMs,omitempty"`
	// IdemKey 幂等键。同一步骤重试时保持不变，从机据此去重：
	// 已执行过就直接回结果，不再执行第二遍。
	//
	// 没有它的话，"从机执行完但结果在回程丢了"会触发重试，
	// 写点位、合闸这类动作就会被执行两次。
	IdemKey string `json:"idemKey,omitempty"`
}

// ResultPayload 一步的执行结果。
type ResultPayload struct {
	Status int    `json:"status"` // 0 成功；-100 abort；-200 跳转；1 脚本失败
	Msg    string `json:"msg,omitempty"`
	// Stage 仅 Status==-200 时有意义：要跳转到的步骤序号。
	Stage     int             `json:"stage,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	ElapsedMS int64           `json:"elapsedMs,omitempty"`
}

// TelemetryPayload slave 上报的采集数据。
type TelemetryPayload struct {
	ModelID string           `json:"modelId"`
	Name    string           `json:"name,omitempty"`
	Status  int32            `json:"status"`
	Points  []TelemetryPoint `json:"points"`
}

// TelemetryPoint 单个点位取值。
type TelemetryPoint struct {
	ID       string  `json:"id"`
	Name     string  `json:"name,omitempty"`
	Des      string  `json:"des,omitempty"`
	Symbol   string  `json:"symbol,omitempty"`
	Address  string  `json:"address,omitempty"`
	Value    float64 `json:"value"`
	StrValue string  `json:"strValue,omitempty"`
	Code     uint    `json:"code"`
	Er       bool    `json:"er"`
	Type     uint    `json:"type"`
	// Meta 点位元数据。少了它，master 侧的分组（meta.type / meta.device /
	// meta.g）与报文脚本里的 meta 取值对从机点位全是空的。
	Meta map[string]string `json:"meta,omitempty"`
}

// OutMessage 一条待发送的报文。
//
// 传输层与应用层共用的最小词汇：app 层决定"发什么、发到哪个主题"，
// 传输层负责把它送出去。放在 domain 里，两边都不必依赖对方。
type OutMessage struct {
	Topic   string
	Payload []byte
}

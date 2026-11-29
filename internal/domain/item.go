// Package domain 是纯领域层：只依赖标准库，不 import 任何外部组件。
//
// 这一层定义"数据项"（可被寻址的东西）、"取值"（读到的结果）和
// "操作"（发出的请求）。它不认识串口、MQTT、gin、SQL。
package domain

import "encoding/json"

// ItemKind 描述一个数据项属于哪一类协议形态。
//
// 这是承认"驱动有两种形态"的落点：Point 只是 KindScalar 的特例，
// 不再被迫承载面向对象协议的语义。
type ItemKind uint8

const (
	// KindScalar 扁平标量：modbus 寄存器、645 数据项。值走 Reading.Scalar。
	KindScalar ItemKind = iota
	// KindObject 面向对象：698.45 的 OAD（OI + 属性）。值走 Reading.Payload。
	KindObject
	// KindInfoDomain 信息域：1376.1 的 AFN / Pn / Fn。值走 Reading.Payload。
	KindInfoDomain
)

func (k ItemKind) String() string {
	switch k {
	case KindScalar:
		return "scalar"
	case KindObject:
		return "object"
	case KindInfoDomain:
		return "info-domain"
	default:
		return "unknown"
	}
}

// Act 点位读写权限。取值与历史配置保持一致，避免迁移时语义漂移。
type Act uint8

const (
	// CanRead 只读
	CanRead Act = iota
	// CanWrite 只写
	CanWrite
	// CanReadWrite 读写
	CanReadWrite
)

func (a Act) CanRead() bool  { return a != CanWrite }
func (a Act) CanWrite() bool { return a != CanRead }

// DataItem 是"可寻址的数据项"，是原 trcb.Point 的泛化。
//
// 与原 Point 的差异：
//   - 去掉运行时字段（Value / StrValue / Code），它们属于 Reading
//   - 去掉上报字段（Er / Symbol 保留仅用于投影，不再参与驱动逻辑）
//   - 增加 Kind，区分标量 / 对象 / 信息域
//
// Spec 是协议自定义的 JSON：地址的结构化表示、类型描述、JSON Schema 引用。
// core 只搬运不解释。
type DataItem struct {
	ID      string
	ModelID string
	Kind    ItemKind

	// Path 原始地址串，由对应协议自己解析。
	//   modbus: "1!400150!B!16"
	//   645:    "040F0102"
	//   698:    "0010:02"（OAD）
	//   1376:   "03:01:01"（AFN:Pn:Fn）
	Path string

	// Spec 协议自定义的结构化描述（JSON）。空表示无需额外描述。
	Spec json.RawMessage

	Name   string
	Desc   string
	Symbol string

	Rate     float64
	Act      Act
	Interval uint16
	Er       bool
}

// ItemRef 是传给驱动的轻量引用，避免把整份配置复制进驱动。
type ItemRef struct {
	ModelID string
	ItemID  string
	Kind    ItemKind
	Path    string
	Spec    json.RawMessage
}

// Ref 从 DataItem 生成驱动用的引用。
func (d DataItem) Ref() ItemRef {
	return ItemRef{
		ModelID: d.ModelID,
		ItemID:  d.ID,
		Kind:    d.Kind,
		Path:    d.Path,
		Spec:    d.Spec,
	}
}

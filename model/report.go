package model

import "time"

type Repost struct {
	//终端id
	Gid string `json:"gid"`
	//上送时间
	GTime time.Time `json:"gtime"`
	//上送数据项
	Data []DataAll `json:"data"`
}

// 设备
type DataAll struct {
	//驱动id
	Device string `json:"device"`
	//设备模型id
	ID string `json:"id"`
	//设备名称
	Name string `json:"name"`
	//点位模型
	Points []PArrys `json:"points"`
}

// 点位模型
type PArrys struct {
	//点位模型id
	ID string `json:"id"`
	//点位数据项
	TData string `json:"tData"`
	//数据项名称
	Name string `json:"name"`
	//数据类型
	Type Type `json:"type"`
	//长值
	StrVal string `json:"strVal"`
	//正常值
	Val float64 `json:"val"`
}

type Type uint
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

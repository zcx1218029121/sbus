package model

import "gorm.io/gorm"

type MainBranch struct {
	ID uint `gorm:"primarykey;autoIncrement"`
	// Seq 唯一标识 和订单绑定
	Seq        string `gorm:"uniqueIndex"`
	Opt        uint
	gorm.Model `json:"-"`
	Stage      uint
	Branch     []*ForkBranch
	Done       bool
	Params     string
	Result     string
	Retry      uint
	// 最大重试次数
	MaxRetry uint
	//时间量状态下 是否在执行该任务  0 默认 1执行
	Mod int
}

// 分支
type ForkBranch struct {
	ID         uint `gorm:"primarykey;autoIncrement"`
	gorm.Model `json:"-"`
	Index      uint
	// 主分支id
	MainBranchID uint `json:"-"`
	// 分支运行脚本
	Script string
	// 分支运行 状态 0表示 正常 1表示意外结束
	Status uint
	// Fork 入参
	Params string
	//Fork 执行值
	Result string
	Des    string
}

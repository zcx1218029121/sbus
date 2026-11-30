package model

import (
	"github.com/dgrijalva/jwt-go"
	"gorm.io/gorm"
)

const (
	// 流程正常结束
	Ok uint16 = iota
	// 因为恐慌结束
	Crash
)

type MainBranch struct {
	ID uint `gorm:"primarykey;autoIncrement"`
	// Seq 唯一标识 和订单绑定
	Seq string `gorm:"uniqueIndex"`
	Opt uint
	//子脚本来自于 本地下装的数据 减少数据消耗
	Local      string
	gorm.Model `json:"-"`
	//主分支状态
	Stage  uint
	Branch []*ForkBranch
	Done   bool
	// 错误码 避免主分支到最后一步 Crash 无法分辨是正常结束还是 Crash
	Code   uint16
	Params string
	Result string
	Retry  uint
	// 最大重试次数
	MaxRetry uint
	// Silent 静默：不向平台发通知（系统内部任务）
	Silent bool `json:"silent"`
	//时间量状态下 是否在执行该任务  0 默认 1执行
	Mod int
	// NextTryTs 下次可重试的时间戳（毫秒）。失败退避用；0 表示立即可执行。
	NextTryTs int64 `json:"-"`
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

// 换电柜登录
type User struct {
	ID         uint `gorm:"primarykey;autoIncrement"`
	gorm.Model `json:"_"`
	//用户名
	Username string `json:"userName"`
	//登录密码
	Password string `json:"password"`
	//安装地址
	Address string `json:"address"`
	//电话
	Phone string `json:"phone"`
	//柜编号
	Gid string `json:"gid"`
	//充放电检查 0脚本检查  1代码检查
	CheckStatus   int `json:"check"`
	StartTs       int64
	EndTs         int64
	NoChargeTimes string `json:"times"`
}

type NoChargeTime struct {
	StrHm int `json:"strHm"`
	EndHm int `json:"endHm"`
}

// token声明
type CustomClaims struct {
	Username string `json:"username"`
	jwt.StandardClaims
}

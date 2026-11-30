package iec104

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/thinkgos/go-iecp5/asdu"
)

// CommandType 一种控制命令类型。
//
// 104 的遥控不是一种报文：单命令、双命令、步调节、三种设定值，
// 报文结构与语义都不同。所以"命令类型"必须由点位声明，
// 驱动才能按类型组报文；否则只能一律发单命令，双命令装置会拒绝。
type CommandType struct {
	// Name 配置里用的短名（地址第二段）
	Name string
	// TypeID 协议类型标识
	TypeID asdu.TypeID
	// Label 给人看的名字
	Label string
	// Kind 取值语义：bool 表示分合，step 表示升降，setpoint 表示设定值
	Kind string
}

// Commands 本驱动支持的命令类型。
var Commands = []CommandType{
	{Name: "sc", TypeID: asdu.C_SC_NA_1, Label: "单命令（分/合）", Kind: "bool"},
	{Name: "dc", TypeID: asdu.C_DC_NA_1, Label: "双命令（分/合）", Kind: "bool"},
	{Name: "rc", TypeID: asdu.C_RC_NA_1, Label: "步调节（升/降）", Kind: "step"},
	{Name: "se_na", TypeID: asdu.C_SE_NA_1, Label: "设定值（归一化）", Kind: "setpoint"},
	{Name: "se_nb", TypeID: asdu.C_SE_NB_1, Label: "设定值（标度化）", Kind: "setpoint"},
	{Name: "se_nc", TypeID: asdu.C_SE_NC_1, Label: "设定值（短浮点）", Kind: "setpoint"},
}

// DefaultCommand 地址没写命令类型时按单命令处理（最常见的遥控）。
func DefaultCommand() CommandType { return Commands[0] }

// CommandByName 按短名取命令类型。
func CommandByName(name string) (CommandType, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, c := range Commands {
		if c.Name == n {
			return c, true
		}
	}
	return CommandType{}, false
}

// CommandByTypeID 按协议类型标识取。
func CommandByTypeID(id asdu.TypeID) (CommandType, bool) {
	for _, c := range Commands {
		if c.TypeID == id {
			return c, true
		}
	}
	return CommandType{}, false
}

// CommandNames 全部短名，报错时列出来。
func CommandNames() []string {
	out := make([]string, 0, len(Commands))
	for _, c := range Commands {
		out = append(out, c.Name)
	}
	return out
}

// ParseAddress 解析点位地址并取出命令类型。
//
//	"16385"      单命令
//	"16385!dc"   双命令
//	"16385!se_nc" 短浮点设定值
func ParseAddressEx(addr string) (asdu.InfoObjAddr, CommandType, error) {
	s := strings.TrimSpace(addr)
	if s == "" {
		return 0, CommandType{}, fmt.Errorf("地址为空")
	}

	parts := strings.Split(s, "!")
	ioa, err := parseIOA(parts[0])
	if err != nil {
		return 0, CommandType{}, err
	}

	if len(parts) < 2 || strings.TrimSpace(parts[1]) == "" {
		return ioa, DefaultCommand(), nil
	}

	ct, ok := CommandByName(parts[1])
	if !ok {
		return 0, CommandType{}, fmt.Errorf("未知的命令类型 %q（可用：%s）",
			parts[1], strings.Join(CommandNames(), ", "))
	}
	return ioa, ct, nil
}

// parseIOA 解析信息对象地址。
func parseIOA(s string) (asdu.InfoObjAddr, error) {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("信息对象地址无效: %q", s)
	}
	if n == 0 {
		return 0, fmt.Errorf("信息对象地址不能为 0")
	}
	return asdu.InfoObjAddr(n), nil
}

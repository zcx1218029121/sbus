package iec104

import (
	"testing"

	"github.com/thinkgos/go-iecp5/asdu"
)

// TestParseAddressWithCommandType 地址第二段声明命令类型。
func TestParseAddressWithCommandType(t *testing.T) {
	cases := []struct {
		addr string
		ioa  uint32
		cmd  string
	}{
		{"16385", 16385, "sc"}, // 默认单命令
		{"16385!sc", 16385, "sc"},
		{"16385!dc", 16385, "dc"},       // 双命令
		{"16385!se_nc", 16385, "se_nc"}, // 短浮点设定值
	}
	for _, c := range cases {
		ioa, ct, err := ParseAddressEx(c.addr)
		if err != nil {
			t.Fatalf("%q 解析失败: %v", c.addr, err)
		}
		if uint32(ioa) != c.ioa {
			t.Fatalf("%q IOA = %d", c.addr, ioa)
		}
		if ct.Name != c.cmd {
			t.Fatalf("%q 命令类型 = %q，期望 %q", c.addr, ct.Name, c.cmd)
		}
	}
}

// TestParseAddressUnknownCommand 未知命令类型要报错并列出可用值。
func TestParseAddressUnknownCommand(t *testing.T) {
	if _, _, err := ParseAddressEx("16385!nope"); err == nil {
		t.Fatal("未知命令类型应报错")
	}
}

// TestCommandTypeIDs 命令类型与 104 类型标识对应关系。
func TestCommandTypeIDs(t *testing.T) {
	want := map[string]asdu.TypeID{
		"sc":    asdu.C_SC_NA_1, // 45
		"dc":    asdu.C_DC_NA_1, // 46
		"rc":    asdu.C_RC_NA_1, // 47
		"se_na": asdu.C_SE_NA_1, // 48
		"se_nb": asdu.C_SE_NB_1, // 49
		"se_nc": asdu.C_SE_NC_1, // 50
	}
	for name, id := range want {
		ct, ok := CommandByName(name)
		if !ok {
			t.Fatalf("%s 未注册", name)
		}
		if ct.TypeID != id {
			t.Fatalf("%s TypeID = %d，期望 %d", name, ct.TypeID, id)
		}
	}

	// 反向查找
	if ct, ok := CommandByTypeID(asdu.C_DC_NA_1); !ok || ct.Name != "dc" {
		t.Fatalf("按类型标识反查失败: %+v", ct)
	}
}

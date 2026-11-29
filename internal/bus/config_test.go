package bus

import (
	"testing"

	"trcb/conf"
)

// TestValidateConfig 角色与必需项的组合校验。
func TestValidateConfig(t *testing.T) {
	cases := []struct {
		name    string
		cfg     conf.Bus
		wantErr bool
	}{
		{"单机无需配置", conf.Bus{Role: "standalone"}, false},
		{"空角色视为单机", conf.Bus{}, false},
		{"master 必须有密钥", conf.Bus{Role: "master"}, true},
		{"master 配了密钥", conf.Bus{Role: "master", Secret: "s"}, false},
		{"slave 必须有地址", conf.Bus{Role: "slave", Secret: "s"}, true},
		{"slave 必须有密钥", conf.Bus{Role: "slave", MasterAddr: "1.2.3.4:9999"}, true},
		{"slave 齐了", conf.Bus{Role: "slave", MasterAddr: "1.2.3.4:9999", Secret: "s"}, false},
		{"密钥只有空白不算", conf.Bus{Role: "master", Secret: "   "}, true},
		{"未知角色", conf.Bus{Role: "boss"}, true},
	}

	for _, c := range cases {
		err := ValidateConfig(c.cfg)
		if (err != nil) != c.wantErr {
			t.Fatalf("%s: err=%v, 期望出错=%v", c.name, err, c.wantErr)
		}
	}
}

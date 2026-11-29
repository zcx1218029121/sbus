package north

import (
	"testing"

	"trcb/conf"
)

// TestValidateNorthConfig 传输方式与必需项。
func TestValidateNorthConfig(t *testing.T) {
	cases := []struct {
		name    string
		cfg     conf.North
		wantErr bool
	}{
		{"http 缺回调", conf.North{Type: "http"}, true},
		{"http 有回调", conf.North{Type: "http", CallBack: "http://x"}, false},
		{"空类型按 http 处理", conf.North{CallBack: "http://x"}, false},
		{"mqtt 缺 broker", conf.North{Type: "mqtt"}, true},
		{"mqtt 缺主题", conf.North{Type: "mqtt", Broker: "tcp://x:1883"}, true},
		{"mqtt 齐全", conf.North{Type: "mqtt", Broker: "tcp://x:1883", ReportTopic: "r"}, false},
		{"未知类型", conf.North{Type: "kafka"}, true},
	}

	for _, c := range cases {
		err := ValidateConfig(c.cfg)
		if (err != nil) != c.wantErr {
			t.Fatalf("%s: err=%v, 期望出错=%v", c.name, err, c.wantErr)
		}
	}
}

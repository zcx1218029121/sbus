package north

import (
	"errors"
	"strings"

	"trcb/conf"
	"trcb/internal/seam"
)

// ValidateConfig 校验北向配置。纯规则，装配层与接口层共用。
func ValidateConfig(cfg conf.North) error {
	switch strings.ToLower(strings.TrimSpace(cfg.Type)) {
	case "http", "":
		if strings.TrimSpace(cfg.CallBack) == "" {
			return errors.New("HTTP 模式必须配置回调地址（CallBack）")
		}
		return nil
	case "mqtt":
		if strings.TrimSpace(cfg.Broker) == "" {
			return errors.New("MQTT 模式必须配置 Broker")
		}
		if strings.TrimSpace(cfg.ReportTopic) == "" {
			return errors.New("MQTT 模式必须配置上报主题（ReportTopic）")
		}
		return nil
	case "iec104":
		if strings.TrimSpace(cfg.TCPAddr) == "" {
			return errors.New("IEC104 模式必须配置监听地址（tcpAddr），如 :2404")
		}
		return nil
	case "tcp":
		if strings.TrimSpace(cfg.TCPAddr) == "" {
			return errors.New("TCP 模式必须配置对端地址（tcpAddr）")
		}
		if _, err := seam.CodecByName(cfg.TCPCodec); err != nil {
			return err
		}
		return nil
	default:
		return errors.New("传输类型只能是 http / mqtt / tcp / iec104")
	}
}

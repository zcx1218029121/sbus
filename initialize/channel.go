package initialize

import (
	"context"

	"trcb/global"
	"trcb/internal/north"
	"trcb/logger"
)

// BranchChannel 创建北向通道。
//
// 结构：Channel（适配 trcb.BranchChannel）
//
//	→ Gateway（有界队列、按序投递、失败退避、幂等）
//	→ Link（MQTT / HTTP）
//
// 换传输只换 Link，编排与上报代码不用动。
func BranchChannel() {
	cfg := global.GVA_CONFIG

	// 先建适配器：Link 收到北向消息时要回调它
	ch := north.NewChannel(cfg.Mqtt.SendTopic, cfg.Mqtt.ReportTopic)

	var link north.Link
	if cfg.BranchMannager.Type == 0 {
		link = north.NewMQTTLink(cfg.Mqtt, ch.Inbound)
	} else {
		link = north.NewHTTPLink(cfg.CallBack)
	}

	gw := north.NewGateway(link, 512)
	ch.SetGateway(gw)

	ctx := context.Background()
	if err := gw.Start(ctx); err != nil {
		logger.Errorf("北向连接层启动失败: %v", err)
	}

	global.GVA_NORTH = gw
	global.BranchChannel = ch
}

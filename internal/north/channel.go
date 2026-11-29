package north

import (
	"context"
	"encoding/json"

	"trcb/model"

	"github.com/gin-gonic/gin"
)

// Channel 把北向连接层适配成 trcb.BranchChannel。
//
// 编排引擎与上报循环继续用原来的接口，底层换成 Gateway + Link：
//   - Publish  → 数据上报（reportTopic）
//   - Notice   → 分支通知（sendTopic）
//   - ReciveChan/Exec/Mount → 北向下发的任务
type Channel struct {
	gw *Gateway

	sendTopic   string
	reportTopic string

	recv chan *model.MainBranch
}

// NewChannel 创建适配器。recv 由外部提供（Switchable 持有稳定通道），
// 这样热切换通道实现时，引擎侧持有的接收通道不会变。recv 为 nil 时自建。
func NewChannel(sendTopic, reportTopic string, recv chan *model.MainBranch) *Channel {
	if recv == nil {
		recv = make(chan *model.MainBranch, 5)
	}
	return &Channel{
		sendTopic:   sendTopic,
		reportTopic: reportTopic,
		recv:        recv,
	}
}

// SetGateway 绑定会话层。传输层构造时需要 Channel.Inbound，故分两步。
func (c *Channel) SetGateway(gw *Gateway) { c.gw = gw }

// Publish 上报数据。
func (c *Channel) Publish(res any) error {
	if c.gw == nil {
		return nil
	}
	raw, ok := res.([]byte)
	if !ok {
		var err error
		raw, err = json.Marshal(res)
		if err != nil {
			return err
		}
	}
	return c.gw.Send(context.Background(), c.reportTopic, raw, "")
}

// Notice 分支通知。
func (c *Channel) Notice(payload []byte) error {
	if c.gw == nil {
		return nil
	}
	return c.gw.Send(context.Background(), c.sendTopic, payload, "")
}

// ReciveChan 北向下发的任务流。
func (c *Channel) ReciveChan() chan *model.MainBranch { return c.recv }

// Exec 注入一个任务（HTTP Mount 与总线都走这里）。
func (c *Channel) Exec(mb *model.MainBranch) {
	select {
	case c.recv <- mb:
	default:
		gwLog.Warnf("接收队列已满，丢弃一条下发任务")
	}
}

// Mount 挂载到 HTTP，接收北向下发的任务。
func (c *Channel) Mount(ctx *gin.Context) {
	var mb model.MainBranch
	if err := ctx.BindJSON(&mb); err != nil {
		ctx.JSON(400, gin.H{"code": 400, "msg": "请求体解析失败: " + err.Error()})
		return
	}
	c.Exec(&mb)
	ctx.JSON(200, gin.H{"code": 200, "msg": "操作成功"})
}

// Inbound 传输层收到北向消息时调用（MQTT 订阅）。
func (c *Channel) Inbound(payload []byte) {
	var mb model.MainBranch
	if err := json.Unmarshal(payload, &mb); err != nil {
		gwLog.Errorf("北向下发消息解析失败: %v", err)
		return
	}
	c.Exec(&mb)
}

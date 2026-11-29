package north

import (
	"context"
	"encoding/json"

	"trcb/internal/domain"
	"trcb/model"

	"github.com/gin-gonic/gin"
)

// Transformer 出站转换端口。
//
// app 层（uplink）实现它；传输层只负责把结果发出去。
type Transformer interface {
	// Apply 把标准报文转成要发送的报文；返回空表示不作转换，
	// 由调用方走默认主题。
	Apply(kind string, standard []byte) ([]domain.OutMessage, error)
}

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

	// transform 出站转换：发出去之前按规则改主题/改报文。可为 nil。
	//
	// 只声明端口，具体规则在 internal/app/uplink —— 传输层不该知道
	// 报文怎么改，只该知道"改完的发这里"。
	transform Transformer

	recv chan *model.MainBranch
}

// NewChannel 创建适配器。recv 由外部提供（Switchable 持有稳定通道），
// 这样热切换通道实现时，引擎侧持有的接收通道不会变。recv 为 nil 时自建。
func NewChannel(sendTopic, reportTopic string, recv chan *model.MainBranch, tr Transformer) *Channel {
	if recv == nil {
		recv = make(chan *model.MainBranch, 5)
	}
	return &Channel{
		sendTopic:   sendTopic,
		reportTopic: reportTopic,
		transform:   tr,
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
	return c.publish("report", raw)
}

// PublishTo 发到指定主题。上报报文脚本可以直接指定主题。
func (c *Channel) PublishTo(topic string, payload []byte) error {
	if c.gw == nil {
		return nil
	}
	return c.gw.Send(context.Background(), topic, payload, "")
}

// Notice 分支通知。
func (c *Channel) Notice(payload []byte) error {
	if c.gw == nil {
		return nil
	}
	return c.publish("notice", payload)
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

// publish 出站统一入口：先尝试适配规则，没有产出则回退到默认主题。
func (c *Channel) publish(kind string, raw []byte) error {
	if c.gw == nil {
		return nil
	}

	if c.transform != nil {
		msgs, err := c.transform.Apply(kind, raw)
		if err != nil {
			gwLog.Errorf("北向报文适配失败 kind=%s: %v", kind, err)
		}
		for _, m := range msgs {
			if err := c.gw.Send(context.Background(), m.Topic, m.Payload, ""); err != nil {
				return err
			}
		}
		if len(msgs) > 0 {
			return nil
		}
	}

	topic := c.reportTopic
	if kind == "notice" {
		topic = c.sendTopic
	}
	return c.gw.Send(context.Background(), topic, raw, "")
}

package branch

import (
	"encoding/json"
	"fmt"
	"time"
	"trcb"
	"trcb/conf"
	"trcb/model"
	"trcb/response"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/gin-gonic/gin"
	"github.com/go-resty/resty/v2"
	"github.com/google/uuid"
)

var _ trcb.BranchChannel = (*MqttBranchChannel)(nil)
var _ trcb.BranchChannel = (*HttpBranchChannel)(nil)

// 分支管理器

type MqttBranchChannel struct {
	ch           chan *model.MainBranch
	topic        string
	cli          mqtt.Client
	receiveTopic string

	reportTopic string
}

// Publish implements trcb.BranchChannel.
func (c *MqttBranchChannel) Publish(req any) error {
	token := c.cli.Publish(c.reportTopic, 1, false, req)
	if token.Error() != nil {
		return token.Error()
	}
	return nil
}

// Mount 挂载到http
func (c *MqttBranchChannel) Mount(ctx *gin.Context) {
	var mb *model.MainBranch
	ctx.BindJSON(&mb)
	c.Exec(mb)
	response.Ok(ctx)
}
func NewMqttBranchChannel(conf conf.Mqtt) trcb.BranchChannel {
	c := &MqttBranchChannel{
		topic:        conf.SendTopic,
		receiveTopic: conf.ReceiveTopic,
		ch:           make(chan *model.MainBranch, 5),
		reportTopic:  conf.ReportTopic,
	}
	clinetOptions := mqtt.NewClientOptions().
		AddBroker(conf.Broker).
		SetUsername(conf.Username).
		SetPassword(conf.Password).
		SetClientID(uuid.New().String())
	clinetOptions.AutoReconnect = true
	clinetOptions.MaxReconnectInterval = 2 * time.Second
	clinetOptions.ConnectRetry = true
	clinetOptions.ConnectRetryInterval = 2 * time.Second
	clinetOptions.SetCleanSession(false)
	clinetOptions.OnConnectionLost = func(c mqtt.Client, err error) {
		log.Error("连接断开", err.Error())
	}
	clinetOptions.OnConnect = func(mqttcli mqtt.Client) {
		log.Error("连接成功 ")
		token := mqttcli.Subscribe(c.receiveTopic, 1, func(mqttcli mqtt.Client, m mqtt.Message) {
			mb := &model.MainBranch{}
			err := json.Unmarshal(m.Payload(), &mb)
			if err != nil {
				log.Error(err)
			}
			c.Exec(mb)
		})
		token.Wait()
	}
	cli := mqtt.NewClient(clinetOptions)
	if token := cli.Connect(); token.Wait() && token.Error() != nil {
		panic(token.Error())
	}

	c.cli = cli
	return c
}

// Recive implements BranchChannel.
func (c *MqttBranchChannel) ReciveChan() chan *model.MainBranch {
	return c.ch
}

// Exec implements BranchChannel.
func (c *MqttBranchChannel) Exec(mb *model.MainBranch) {
	c.ch <- mb
}

// Notice implements BranchChannel.
func (c *MqttBranchChannel) Notice(payload []byte) error {
	token := c.cli.Publish(c.topic, 1, false, payload)
	if token.Error() != nil {
		return token.Error()
	}
	return nil
}

// 通知回调会通过 http调用返回
type HttpBranchChannel struct {
	callBack string
	ch       chan *model.MainBranch
	cli      *resty.Client
}

/**

func report(res any) error {
	req, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return global.GVA_APP.Send(&trcb.LogicFrame{Cmd: trcb.Report, PayLoad: string(req)})

}
**/

// Publish implements trcb.BranchChannel.
func (c *HttpBranchChannel) Publish(res any) error {
	// 调用方（report）已经 marshal 过，传给这里的是 []byte。
	// 再 json.Marshal 一次会把它变成 base64 字符串，平台侧收到的不再是对象。
	if raw, ok := res.([]byte); ok {
		return c.Notice(raw)
	}

	req, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return c.Notice(req)
}

func NewHttpBranchChannel(callBack string) trcb.BranchChannel {

	return &HttpBranchChannel{
		callBack: callBack,
		// 重试用于抵消回调服务的瞬时抖动，但必须有界：
		// 原先是 SetRetryCount(1024) 且没有超时，一旦回调地址不可达
		// （或压根没配），每个任务结束都会空转上千次，把编排引擎的
		// 主循环一起卡住 —— 调度全线停摆。
		cli: resty.New().SetRetryCount(3).SetTimeout(5 * time.Second),
		ch:  make(chan *model.MainBranch, 5),
	}

}

// Exec implements BranchChannel.
func (c *HttpBranchChannel) Exec(mb *model.MainBranch) {
	c.ch <- mb
}

// 被调用方 应该 返回 {"seq":"",}
// Notice implements BranchChannel.
func (c *HttpBranchChannel) Notice(payload []byte) error {
	// 没配回调地址是配置状态，不是瞬时故障：直接失败，不要重试
	if c.callBack == "" {
		return fmt.Errorf("未配置回调地址（BranchMannager.CallBack），通知未发出")
	}

	var result CallBackResp
	// result 暂时没有调用
	_, err := c.cli.R().SetHeader("Content-Type", "application/json").
		SetBody(payload).
		SetResult(&result).
		Post(c.callBack)
	if err != nil {
		return err
	}
	return nil
}

// ReciveChan implements BranchChannel.
func (c *HttpBranchChannel) ReciveChan() chan *model.MainBranch {
	return c.ch
}

// 挂载http 服务
func (c *HttpBranchChannel) Mount(ctx *gin.Context) {
	var mb *model.MainBranch
	ctx.BindJSON(&mb)
	c.Exec(mb)
	response.Ok(ctx)
}

type CallBackResp struct {
	Seq uint64 `json:"seq"`
}

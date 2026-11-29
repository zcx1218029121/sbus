package north

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"

	"trcb/conf"
)

var (
	errNoCallback = errors.New("未配置北向回调地址")
	errNotReady   = errors.New("北向连接未就绪")
)

func errBadStatus(code int) error {
	return fmt.Errorf("北向回调返回 HTTP %d", code)
}

// MQTTLink 用 MQTT 发布/订阅。
type MQTTLink struct {
	cli       mqtt.Client
	topics    []string
	onInbound func(topic string, payload []byte)

	mu    sync.RWMutex
	state State
}

// NewMQTTLink 创建 MQTT 传输。onInbound 收到北向下发的消息时回调。
func NewMQTTLink(c conf.Mqtt, topics []string, onInbound func(topic string, payload []byte)) *MQTTLink {
	l := &MQTTLink{
		topics:    topics,
		onInbound: onInbound,
		state:     StateConnecting,
	}

	opts := mqtt.NewClientOptions().
		AddBroker(c.Broker).
		SetUsername(c.Username).
		SetPassword(c.Password).
		SetClientID(uuid.New().String())
	opts.AutoReconnect = true
	opts.MaxReconnectInterval = 2 * time.Second
	opts.ConnectRetry = true
	opts.ConnectRetryInterval = 2 * time.Second
	opts.SetCleanSession(false)
	opts.OnConnectionLost = func(mqtt.Client, error) {
		l.setState(StateBackoff)
	}
	opts.OnConnect = func(cli mqtt.Client) {
		l.setState(StateOnline)
		for _, topic := range l.topics {
			if topic == "" {
				continue
			}
			t := topic
			cli.Subscribe(t, 1, func(_ mqtt.Client, m mqtt.Message) {
				if l.onInbound != nil {
					l.onInbound(m.Topic(), m.Payload())
				}
			})
		}
	}

	l.cli = mqtt.NewClient(opts)
	return l
}

func (l *MQTTLink) Name() string { return "mqtt" }

func (l *MQTTLink) State() State {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.state
}

func (l *MQTTLink) setState(s State) {
	l.mu.Lock()
	l.state = s
	l.mu.Unlock()
}

func (l *MQTTLink) Start(ctx context.Context) error {
	token := l.cli.Connect()
	if !token.WaitTimeout(5 * time.Second) {
		// 连不上不算启动失败：paho 会自己重连，Gateway 负责缓冲
		l.setState(StateBackoff)
		return nil
	}
	if err := token.Error(); err != nil {
		l.setState(StateBackoff)
		return nil
	}
	l.setState(StateOnline)
	return nil
}

func (l *MQTTLink) Send(ctx context.Context, topic string, payload []byte) error {
	if !l.cli.IsConnectionOpen() {
		l.setState(StateBackoff)
		return errNotReady
	}
	token := l.cli.Publish(topic, 1, false, payload)
	if !token.WaitTimeout(3 * time.Second) {
		l.setState(StateBackoff)
		return errNotReady
	}
	if err := token.Error(); err != nil {
		l.setState(StateBackoff)
		return err
	}
	return nil
}

func (l *MQTTLink) Close(ctx context.Context) error {
	l.setState(StateClosed)
	l.cli.Disconnect(250)
	return nil
}

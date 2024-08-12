package core

import (
	"time"
	"trcb/conf"
	"trcb/logger"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
)

var log = logger.WithField("Mqtt🤵", "mqtt")

func Mqtt(config conf.Mqtt) (mqtt.Client, error) {
	clinetOptions := mqtt.NewClientOptions().
		AddBroker(config.Broker).
		SetUsername(config.Username).
		SetPassword(config.Password).
		SetClientID(uuid.New().String())
	clinetOptions.AutoReconnect = true
	clinetOptions.MaxReconnectInterval = 2 * time.Second
	clinetOptions.ConnectRetry = true
	clinetOptions.ConnectRetryInterval = 2 * time.Second
	clinetOptions.SetCleanSession(false)
	clinetOptions.OnConnectionLost = func(c mqtt.Client, err error) {
		log.Error("连接失败", err.Error())
	}
	clinetOptions.OnConnect = func(c mqtt.Client) {
		log.Error("连接成功 ")
	}
	client := mqtt.NewClient(clinetOptions)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		return nil, token.Error()
	}
	return client, nil
}

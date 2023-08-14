package main

import (
	"encoding/binary"
	"encoding/json"
	"math/rand"
	"net"
	"time"
	"trcb"
	"trcb/logger"
	"trcb/mb"
	"trcb/tcp"
	"trcb/tcp/decoder"
)

func main() {
	_ = logger.Init(logger.Settings{
		Level:    "trace",
		Filename: "./data/gateway.log",
	})
	cli := tcp.NewClientWithProps("1", "", trcb.Meta{}, tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	err := cli.Connect("down.zanp.cn:5004")
	if err != nil {
		println(err.Error())
	}
	rand.Seed(time.Now().UnixNano())
	dev := mb.NewDevice(cli, trcb.Model{Points: []trcb.Point{
		{Address: "1!400012", ID: "3", Rate: 0.01},
	}})

	go func() {
		for {
			time.Sleep(1 * time.Second)
			resp, _ := dev.Push(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "3", Value: float64(rand.Intn(200000))}}})
			data, _ := json.Marshal(resp)
			println(string(data))
		}

	}()
	dev.ReadLoop()

}

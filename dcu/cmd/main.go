package main

import (
	"time"
	"trcb"
	"trcb/dcu"
)

func main() {
	app := dcu.NewDcuApp("127.0.0.1:7788")
	for {
		time.Sleep(5 * time.Second)
		err := app.Report(&trcb.LogicFrame{Cmd: "report", Meta: trcb.Meta{
			"did": "3039",
		}, Points: []trcb.Point{{Meta: trcb.Meta{"mid": "010203040506"}, ID: "1", Value: 100}}})
		if err != nil {
			println(err.Error())
		}
	}

}

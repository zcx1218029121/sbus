package main

import (
	"encoding/binary"
	"net"
	"time"
	"trcb"
	"trcb/dcu"
	"trcb/tcp"
	"trcb/tcp/decoder"
)

func main() {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(dcuUp)
	cli.Connect(trcb.DialerContext{Address: "127.0.0.1:8888", Timeout: trcb.DefaultReadWait})
	t := time.NewTicker(1 * time.Second)
	cli.Send(dcu.MarshalFrame(*dcu.Ping(1234567)))
	for _ = range t.C {
		cli.Send(dcu.MarshalFrame(*dcu.NewMeterFramePkt(false, false, 1234567, 0x13, []dcu.Meter{
			dcu.NewMeter(false, [6]byte{0x1, 0x2, 0x3, 0x4, 0x5}, []dcu.DiData{}, []dcu.AiData{dcu.NewAiData(123, 200)}, []dcu.PiData{})})))
	}

}
func dcuUp(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
	return decoder.NewLengthFieldBasedConn(rawConn, 4, 65535, 2, 0, 0, binary.LittleEndian)
}

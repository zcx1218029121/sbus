package main

import (
	"encoding/binary"
	"net"
	"trcb"
	"trcb/mb"
	"trcb/tcp"
	"trcb/tcp/decoder"
)

func main() {
	cli := tcp.NewClientWithProps("1", "", trcb.Meta{}, tcp.ClientOptions{})

	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	err := cli.Connect("down.zanp.cn:5004")
	if err != nil {
		println(err.Error())
	}

	dev := mb.NewDevice(cli, trcb.Model{Points: []trcb.Point{
		{ID: "1!400001"}, {ID: "1!400002"}, {ID: "1!400003"},
		{ID: "1!400004"}, {ID: "1!400005"}, {ID: "1!400006"},
		{ID: "1!400007"}, {ID: "1!400008"}, {ID: "1!400009"},
		{ID: "1!400010"}, {ID: "1!400011"}, {ID: "1!400012"},
		{ID: "1!400013"}, {ID: "1!400014"}, {ID: "1!400015"},
		{ID: "1!400016"}, {ID: "1!400017"}, {ID: "1!400018"},
		{ID: "1!400019"}, {ID: "1!400020"}, {ID: "1!400021"},
		{ID: "2!401007"}, {ID: "2!401008"}, {ID: "2!401009"},
		{ID: "2!401010"}, {ID: "2!401011"}, {ID: "2!401012"},
		{ID: "2!401013"}, {ID: "2!401014"}, {ID: "2!401015"},
		{ID: "2!401016"}, {ID: "2!401017"}, {ID: "2!401018"},
		{ID: "2!401019"}, {ID: "2!401020"},
		{ID: "2!402003"}, {ID: "2!402004"}, {ID: "2!402005"},
		{ID: "2!402006"}, {ID: "2!402007"}, {ID: "2!402008"},
		{ID: "2!402009"}, {ID: "2!402010"}, {ID: "2!402011"},
		{ID: "2!402012"}, {ID: "2!402013"}, {ID: "2!402014"},
		{ID: "2!402015"}, {ID: "2!402016"},
	}})
	dev.ReadLoop()

}

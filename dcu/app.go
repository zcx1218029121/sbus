package dcu

import (
	"encoding/binary"
	"encoding/hex"
	"net"
	"strconv"
	"trcb"
	"trcb/tcp"
	"trcb/tcp/decoder"
)

var _ trcb.App = (*DcuApp)(nil)

type DcuApp struct {
	trcb.Client
	address string
	ch      chan *trcb.LogicFrame
}

func NewDcuApp(address string) trcb.App {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(dcuUp)
	cli.Connect(trcb.DialerContext{Address: address, Timeout: trcb.DefaultReadWait})
	dcuApp := &DcuApp{address: address, Client: cli, ch: make(chan *trcb.LogicFrame, 10)}
	dcuApp.Connect(trcb.DialerContext{Address: address, Timeout: trcb.DefaultReadWait})

	return dcuApp
}

// ReciveChan implements trcb.App.
func (app *DcuApp) ReciveChan() chan *trcb.LogicFrame {
	return app.ch
}

// 
func (app *DcuApp) Report(frame *trcb.LogicFrame) error {
	// 数据上报
	if frame.Cmd == "report" {
		var did uint32
		var cot Cot = 0x03
		if raw, ok := frame.Meta["did"]; ok {
			if id, err := strconv.ParseInt(raw, 16, 32); err == nil {
				did = uint32(id)
			}
		}
		if rawCot, ok := frame.Meta["cot"]; ok {
			if dcot, err := strconv.Atoi(rawCot); err == nil {
				cot = Cot(dcot)
			}
		}
		metersGroup := make(map[string][]trcb.Point)
		// 添加point
		for _, p := range frame.Points {
			if mid, ok := p.Meta["mid"]; ok {
				metersGroup[mid] = append(metersGroup[mid], p)

			}
		}
		var actMetersGroup []Meter
		// 此处已排序完成

		for mid, ps := range metersGroup {
			var di []DiData
			var ai []AiData
			var pi []PiData
			for _, p := range ps {
				switch p.Type {
				case trcb.Float64:
				default:

					var did uint32 = 0
					if id, err := strconv.ParseInt(p.ID, 16, 32); err == nil {
						did = uint32(id)
					}
					ai = append(ai, NewAiData(did, float32(p.Value)))

				}
			}
			data, err := hex.DecodeString(mid)
			if err == nil {
				actMetersGroup = append(actMetersGroup, NewMeter(false, [6]byte{data[0], data[1], data[2], data[3], data[4], data[5]}, di, ai, pi))
			}
		}
		return app.Client.Send(MarshalFrame(*NewMeterFramePkt(false, false, did, cot, actMetersGroup)))
	}
	return nil
}

func dcuUp(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
	return decoder.NewLengthFieldBasedConn(rawConn, 4, 65535, 2, 0, 0, binary.LittleEndian)
}

package mb

import (
	"encoding/binary"
	"errors"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"trcb"
	"trcb/logger"
	"trcb/tcp"
	"trcb/tcp/decoder"
)

var log = logger.WithField("🚀", "modbus")
var _ trcb.Device = (*Device)(nil)

func init() {
	// trcb.Registration("modbus", func(id, address string) trcb.Device {
	// 	return NewDeviceWithAddress(address, id)
	// })
	trcb.Registration("modbus", func(id string, ctx trcb.DialerContext) trcb.Device {
		if ctx.Address != "" {
			dev := NewDeviceWithCtx(ctx, id)
			dev.Connect(dev.ctx)
			return dev
		} else {
			dev := NewDeviceWithCtx(ctx, id)
			dev.SetDialer(&tcp.DefaultRtuDialer{})
			dev.Connect(dev.ctx)
			return dev
		}

	})
}

// Modbus 设备封装 负责把原始报文 封装成逻辑协议
type Device struct {
	ctx trcb.DialerContext
	sync.Mutex
	trcb.Client
	id string
}

// ID implements trcb.Device.
func (d *Device) ID() string {
	return d.id
}

func NewDeviceWithCtx(ctx trcb.DialerContext, Id string) *Device {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	return &Device{Client: cli, ctx: ctx, id: Id}
}

// 支持批量点位写入设定值
func (d *Device) Push(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	// 串口 睡眠时间
	// 不抱着锁睡
	time.Sleep(time.Duration(d.ctx.Delay) * time.Millisecond)
	d.Lock()
	defer d.Unlock()
	_ = d.Connect(d.ctx)
	if lf.Cmd == trcb.Read {
		return d.doRead(lf)
	}
	if lf.Cmd != trcb.Write {
		return nil, errors.New("no Supported Cmd")
	}
	resp := []trcb.Point{}
	for _, p := range lf.Points {
		data, err := buildWriteRequest(p)
		if err != nil {
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: err.Error()})
			continue
		}
		err = d.Send(data)
		log.Debugf("send [%x]", data)
		if err != nil {
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: err.Error()})
			continue
		}
		f := make([]byte, 4)
		functionFail := data[1] | 0x80
		err = d.ReadRaw(f)
		if err != nil {
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: err.Error()})
			continue
		}
		var payload []byte
		if f[1] == functionFail {
			payload = make([]byte, 1)
			err = d.ReadRaw(payload)
			if err != nil {
				resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: err.Error()})
				continue
			}
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: "modbus error"})
			continue
		} else {
			payload = make([]byte, 4)
			err = d.ReadRaw(payload)
			if err != nil {
				resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: err.Error()})
				continue
			}
		}
		frame := append(f, payload...)
		log.Debugf("read [%x]", frame)
		paload := frame[3:]
		crc, expect := CRC16(frame[:len(frame)-2]), binary.LittleEndian.Uint16(paload[len(paload)-2:])
		if crc != expect {
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: "crc error"})
			continue
		}
		resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, StrValue: "ok"})
	}
	return &trcb.LogicFrame{Cmd: trcb.Write, Points: resp}, nil
}

// doRead 读取设备的device
func (d *Device) doRead(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	result := []trcb.Point{}
	pg := Groups(lf.Points)
	for _, v := range pg {
		for _, g := range v {
			data, err := buildRequest(g)
			if err != nil {
				log.Error(err.Error())
				continue
			}
			uword, err := d.sendAndRead(data)
			if err != nil {
				log.Error(err.Error())
				continue
			}
			if len(uword) != len(g.Mp) {
				log.Errorf("size error")
				continue
			}
			for i, mp := range g.Mp {
				if mp.Rate == 0 {
					mp.Rate = 1
				}
				result = append(result, trcb.Point{ID: mp.ID, Name: mp.Name, Address: mp.Address, Rate: mp.Rate, Value: float64(uword[i]) * mp.Rate, Symbol: mp.Symbol})
			}
		}
	}
	return &trcb.LogicFrame{Cmd: trcb.Read, Points: result, PayLoad: "ok"}, nil
}

//发送并读取 报文
func (d *Device) sendAndRead(data []byte) ([]uint16, error) {
	log.Debugf("send [%x]", data)
	err := d.Send(data)
	if err != nil {
		d.Close()
		return nil, err
	}
	time.Sleep(time.Duration(d.ctx.Delay) * time.Millisecond)
	f, err := d.Read()
	if err != nil {
		d.Close()
		return nil, err
	}
	log.Debugf("read [%x]", f.GetPayload())

	frame := f.GetPayload()
	paload := frame[3:]
	crc, expect := CRC16(frame[:len(frame)-2]), binary.LittleEndian.Uint16(paload[len(paload)-2:])
	if crc != expect {
		return nil, errors.New("CRC ERR")
	}
	uword := bytes2Uint16(paload[:len(paload)-2])
	return uword, nil
}

// modbus 点位
type modbusPoint struct {
	trcb.Point
	salveId int64
	offset  int64
	fun     int
}

func newModbusPoint(p trcb.Point) *modbusPoint {
	meta := strings.Split(p.Address, "!")
	if len(meta) < 2 {
		return nil
	}
	sid, err := strconv.ParseInt(meta[0], 10, 64)
	if err != nil {
		return nil
	}
	rawAddress, err := strconv.ParseInt(meta[1], 10, 64)
	if err != nil {
		println(err)
		return nil
	}
	return &modbusPoint{
		Point:   p,
		salveId: sid,
		fun:     FuncCodeReadHoldingRegisters,
		offset:  rawAddress - 400001,
	}
}

// modus 分组
type Group struct {
	salveId int64
	fun     int
	start   int
	Mp      []*modbusPoint
}

// 根据slaveId 进行分组
func GroupsBySid(ps []trcb.Point) map[byte][]*modbusPoint {
	sgroup := make(map[byte][]*modbusPoint)
	for _, p := range ps {
		mb := newModbusPoint(p)
		if sg, ok := sgroup[byte(mb.salveId)]; ok {
			sg = append(sg, mb)
			sgroup[byte(mb.salveId)] = sg
		} else {
			sg = make([]*modbusPoint, 0)
			sg = append(sg, mb)
			sgroup[byte(mb.salveId)] = sg
		}
	}
	for _, v := range sgroup {
		sort.SliceStable(v, func(i, j int) bool {
			return v[i].offset < v[j].offset
		})

	}
	return sgroup
}

// 对modbus point 进行分组  根据分组构建modbus 请求
func Groups(ps []trcb.Point) map[byte][]*Group {
	sps := GroupsBySid(ps)
	result := make(map[byte][]*Group)
	for sid, v := range sps {
		group := &Group{salveId: int64(sid), fun: FuncCodeReadHoldingRegisters, Mp: make([]*modbusPoint, 0)}
		prev := v[0]
		result[sid] = []*Group{}
		for _, mp := range v {
			if mp.offset != prev.offset+1 {
				if len(group.Mp) != 0 {
					result[sid] = append(result[sid], group)
				}
				// 设置下一个请求组的点位
				group = &Group{salveId: int64(sid), start: int(mp.offset), fun: FuncCodeReadHoldingRegisters, Mp: make([]*modbusPoint, 0)}
			}
			group.Mp = append(group.Mp, mp)
			prev = mp
		}
		// 添加最后一组
		result[sid] = append(result[sid], group)
	}
	return result
}

// 创建循环读取响应
func buildRequest(group *Group) ([]byte, error) {
	frame := &protocolFrame{make([]byte, 0, rtuAduMaxSize)}
	aduRequest, err := frame.encodeRTUFrame(byte(group.salveId), ProtocolDataUnit{
		FuncCode: FuncCodeReadHoldingRegisters,
		Data:     uint162Bytes(uint16(group.start), uint16(len(group.Mp))),
	})
	if err != nil {
		return nil, err
	}
	return aduRequest, nil

}
func buildWriteRequest(p trcb.Point) ([]byte, error) {
	mp := newModbusPoint(p)

	if mp == nil {
		return nil, errors.New("point is error")
	}
	if mp.Rate == 0 {
		mp.Rate = 1
	}
	frame := &protocolFrame{make([]byte, 0, rtuAduMaxSize)}
	aduRequest, err := frame.encodeRTUFrame(byte(mp.salveId), ProtocolDataUnit{
		FuncCode: FuncCodeWriteMultipleRegisters,
		Data:     pduDataBlockSuffix(uint162Bytes(uint16(mp.Value/mp.Rate)), uint16(mp.offset), 1),
	})
	if err != nil {
		return nil, err
	}
	return aduRequest, nil

}

package mb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"trcb"
	"trcb/logger"
	"trcb/tcp"
	"trcb/tcp/decoder"
)

var log = logger.WithField("🚀", "modbus")

var _ trcb.Device = (*Device)(nil)

func (d *Device) SetInterval(delay uint64) {
	d.ctx.Delay = int64(delay)
}
func init() {
	registerProtocolMeta()
	// 支持mobus RTU 协议
	trcb.Registration("modbus", func(id string, ctx trcb.DialerContext) trcb.Device {
		// tcp cover rtu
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
	trcb.Registration("modbus-tcp", func(id string, ctx trcb.DialerContext) trcb.Device {
		if ctx.Address != "" {
			dev := NewDeviceWithCtxTcp(ctx, id)
			dev.Connect(dev.ctx)
			return dev
		} else {
			// rtu cover tcp
			dev := NewDeviceWithCtxTcp(ctx, id)
			dev.SetDialer(&tcp.DefaultRtuDialer{})
			dev.Connect(dev.ctx)
			return dev
		}
	})
	trcb.Registration("modbus-ASCII", func(id string, ctx trcb.DialerContext) trcb.Device {
		// tcp cover ASCII
		if ctx.Address != "" {
			dev := NewDeviceWithCtxASCII(ctx, id)
			err := dev.Connect(dev.ctx)
			if err != nil {
				println(err.Error())
			}
			return dev
		} else {
			dev := NewDeviceWithCtxASCII(ctx, id)
			dev.SetDialer(&tcp.DefaultRtuDialer{})
			err := dev.Connect(dev.ctx)
			if err != nil {
				println(err.Error())
			}
			return dev
		}
	})
}

// Modbus 设备封装 负责把原始报文 封装成逻辑协议
type Device struct {
	ctx trcb.DialerContext
	sync.Mutex
	*client
	id string
}

// ID implements trcb.Device.
func (d *Device) ID() string {
	return d.id
}
func (d *Device) send(slaveID byte, request ProtocolDataUnit) (ProtocolDataUnit, error) {
	var response ProtocolDataUnit
	frame := &protocolFrame{make([]byte, 0, rtuAduMaxSize)}
	aduRequest, err := frame.encodeRTUFrame(slaveID, request)
	if err != nil {
		return response, err
	}
	aduResponse, err := d.SendRawFrame(aduRequest)
	if err != nil {
		return response, err
	}
	rspSlaveID, pdu, err := decodeRTUFrame(aduResponse)
	if err != nil {
		return response, err
	}
	response = ProtocolDataUnit{pdu[0], pdu[1:]}
	err = verify(slaveID, rspSlaveID, request, response)
	return response, err
}

func NewDeviceWithCtx(ctx trcb.DialerContext, Id string) *Device {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	return &Device{client: &client{ClientProvider: &RTUClientProvider{Client: cli, ctx: ctx, pool: rtuPool}}, ctx: ctx, id: Id}
}
func NewDeviceWithCtxTcp(ctx trcb.DialerContext, Id string) *Device {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	return &Device{client: &client{ClientProvider: &TCPClientProvider{Client: cli, ctx: ctx, pool: tcpPool}}, ctx: ctx, id: Id}
}
func NewDeviceWithCtxASCII(ctx trcb.DialerContext, Id string) *Device {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	return &Device{client: &client{ClientProvider: &ASCIIClientProvider{Client: cli, ctx: ctx, pool: asciiPool}}, ctx: ctx, id: Id}
}
func (d *Device) Push(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	if lf.Cmd == trcb.Read {
		return d.doRead(lf)
	}
	if lf.Cmd != trcb.Write {
		return nil, errors.New("no Supported Cmd")
	}
	resp := []trcb.Point{}
	var waitGroup []trcb.Point
	for _, p := range lf.Points {
		mp := newModbusPoint(p)
		if mp == nil {
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, Type: p.Type, StrValue: "illegal address"})
			continue
		}
		if mp.Rate == 0 {
			mp.Rate = 1
		}
		//先发送单个设置的点位
		if mp.wfun != 16 && mp.fun != 15 {
			err := d.WriteRequest(mp)
			if err != nil {
				resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, Type: p.Type, StrValue: err.Error()})
				continue
			} else {
				resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, Type: p.Type, StrValue: "ok"})
			}
		} else {
			waitGroup = append(waitGroup, p)
		}

	}
	// 分组批量的点位
	for _, v := range groups(waitGroup) {
		for _, g := range v {
			err := d.writeRequestGroup(g)
			if err != nil {
				for _, mp := range g.Mp {
					mp.Point.StrValue = err.Error()
					resp = append(resp, mp.Point)
				}
			} else {
				for _, mp := range g.Mp {
					mp.Point.StrValue = "ok"
					resp = append(resp, mp.Point)
				}
			}
		}
	}
	return &trcb.LogicFrame{Cmd: trcb.Write, Points: resp}, nil
}

// doRead 读取设备的device
func (d *Device) doRead(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	result := []trcb.Point{}
	pg := groups(lf.Points)
	for _, v := range pg {
		for _, g := range v {
			data, err := d.ReadRequest(g)
			if err != nil {
				errorFrame, _ := json.Marshal(g)
				log.Errorf("%s read errors : %s ", string(errorFrame), err.Error())
				for _, mp := range g.Mp {
					mp.StrValue = err.Error()
					mp.Code = 1
					result = append(result, mp.Point)
				}
				continue
			}
			result = append(result, g.ParsePointValue(bytes.NewBuffer(data))...)
		}
	}
	return &trcb.LogicFrame{Cmd: trcb.Read, Points: result, PayLoad: "ok"}, nil
}

func (d *Device) ReadRequest(group *Group) ([]byte, error) {
	switch group.fun {
	case FuncCodeReadHoldingRegisters:
		return d.ReadHoldingRegistersBytes(byte(group.salveId), uint16(group.start), uint16(group.size))
	default:
		return d.ReadInputRegistersBytes(byte(group.salveId), uint16(group.start), uint16(group.size))
	}
}

// 写入单个点
func (d *Device) WriteRequest(mp *modbusPoint) error {
	switch mp.Ident.fun {
	case FuncCodeReadCoils:
		return d.WriteSingleCoil(mp.Ident.slaveId, uint16(mp.offset), mp.Value == 1)
	case FuncCodeReadHoldingRegisters:
		if mp.quantitySize() == 1 {
			// 这里依然支持 对 写入为 16的点位进行处理 是为覆盖默认行为
			if mp.wfun == 16 {
				return d.WriteMultipleRegistersBytes(mp.Ident.slaveId, uint16(mp.offset), 1, writePoint(mp))
			} else {
				return d.WriteSingleRegister(mp.Ident.slaveId, uint16(mp.offset), uint16(mp.Value/mp.Rate))
			}
		} else {
			return d.WriteMultipleRegistersBytes(mp.Ident.slaveId, uint16(mp.offset), uint16(mp.quantitySize()), writePoint(mp))
		}
	}
	return nil
}
func (d *Device) writeRequestGroup(group *Group) error {
	// 先不考虑批量写入离散寄存器
	// switch group.fun {
	// case FuncCodeReadCoils:
	// 	return d.WriteMultipleCoils(byte(group.salveId), uint16(group.start), mp.Value == 1)
	// case FuncCodeReadHoldingRegisters:
	bf := bytes.NewBuffer(make([]byte, 0))
	for _, mp := range group.Mp {
		_, err := bf.Write(writePoint(mp))
		if err != nil {
			return err
		}
	}
	return d.WriteMultipleRegistersBytes(byte(group.salveId), uint16(group.start), uint16(group.size), bf.Bytes())

}

// 地址格式：slave!register[!B|L[!writeFunc]]
// 与 newModbusPoint / address2Funoffset 的解析保持一致。
func registerProtocolMeta() {
	schema := trcb.AddressSchema{
		Title:     "Modbus 地址",
		Example:   "1!400001!B!16",
		Template:  "{slave}!{register}!{order}!{writeFunc}",
		Separator: "!",
		Fields: []trcb.AddressField{
			{Key: "slave", Label: "从站号", Type: "int", Required: true, Default: "1", Hint: "通常是 1-247"},
			{
				Key: "register", Label: "寄存器", Type: "int", Required: true,
				Hint: "000001 线圈 / 100001 输入 / 300001 输入寄存器 / 400001 保持寄存器",
			},
			{
				Key: "order", Label: "字节序", Type: "select", Default: "B",
				Options: []trcb.FieldOption{{Value: "B", Label: "B 大端"}, {Value: "L", Label: "L 小端"}},
			},
			{Key: "writeFunc", Label: "写功能码", Type: "int", Hint: "可选，留空由驱动推断"},
		},
	}
	// 本协议唯一会用到的元数据键：Str / Hex / Arry 的读取长度。
	// protoSize 里按 len/2 换算寄存器数量，缺省按 24 个寄存器。
	pointMeta := []trcb.MetaField{
		{
			Key: "len", Label: "读取长度(十六进制字符数)", Type: "int",
			Hint: "驱动按 len/2 换算寄存器数；留空按 24 个寄存器（48 字节）读取。旧键 sLen 同样被接受。",
		},
	}

	for _, name := range []string{"modbus", "modbus-tcp", "modbus-ASCII"} {
		trcb.RegisterProtocolMeta(trcb.ProtocolMeta{Name: name, Address: schema, PointMeta: pointMeta})
	}
}

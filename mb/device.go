package mb

import (
	"bytes"
	"encoding/binary"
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

func init() {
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
	for _, p := range lf.Points {
		err := d.WriteRequest(p)
		if err != nil {
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, Type: p.Type, StrValue: err.Error()})
			continue
		} else {
			resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, Address: p.Address, Symbol: p.Symbol, Type: p.Type, StrValue: "ok"})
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
				log.Error(err.Error())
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
func (d *Device) WriteRequest(p trcb.Point) error {
	mp := newModbusPoint(p)
	if mp == nil {
		return errors.New("point is error")
	}
	if mp.Rate == 0 {
		mp.Rate = 1
	}
	switch mp.Ident.fun {
	case FuncCodeReadCoils:
		return d.WriteSingleCoil(mp.Ident.slaveId, uint16(mp.offset), p.Value == 1)
	case FuncCodeReadHoldingRegisters:
		if mp.quantitySize() == 1 {
			if mp.wfun == 16 {
				return d.WriteMultipleRegistersBytes(mp.Ident.slaveId, uint16(mp.offset), 1, writePoint(mp))
			} else {
				return d.WriteSingleRegister(mp.Ident.slaveId, uint16(mp.offset), uint16(p.Value))
			}
		} else {
			return d.WriteMultipleRegistersBytes(mp.Ident.slaveId, uint16(mp.offset), uint16(mp.quantitySize()), writePoint(mp))
		}

	}
	return nil
}

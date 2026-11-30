// Package iec104 把 IEC 60870-5-104 当作南向协议：本机作为主站（客户端），
// 连到装置（RTU/子站）采集遥测、下发遥控。
//
// 与 Modbus 的差别：104 是"面向连接 + 主动上送"的协议。连上后发一次总召唤，
// 装置把当前值整包上送，之后靠自发报文更新。所以驱动侧维护一份最新值缓存，
// 采集循环读缓存即可，不需要逐点请求。
package iec104

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"trcb"
	"trcb/logger"

	"github.com/thinkgos/go-iecp5/asdu"
	"github.com/thinkgos/go-iecp5/cs104"
)

var log = logger.WithField("⚡", "iec104")

var _ trcb.Device = (*Device)(nil)

// 默认参数：公共地址 1、IOA 2 字节、原因 2 字节（104 常用配置）
var defaultParams = &asdu.Params{CauseSize: 2, CommonAddrSize: 2, InfoObjAddrSize: 3, InfoObjTimeZone: time.UTC}

func init() {
	registerProtocolMeta()
	trcb.Registration("iec104", func(id string, ctx trcb.DialerContext) trcb.Device {
		d := NewDevice(ctx, id)
		d.Start()
		return d
	})
}

// Device 104 主站设备。
type Device struct {
	ctx trcb.DialerContext
	id  string

	cli *cs104.Client

	mu     sync.RWMutex
	values map[asdu.InfoObjAddr]float64
	at     map[asdu.InfoObjAddr]time.Time

	state int32 // 0 未连接 1 已连接
	once  sync.Once
}

// NewDevice 创建设备（未连接）。
func NewDevice(ctx trcb.DialerContext, id string) *Device {
	return &Device{
		ctx:    ctx,
		id:     id,
		values: map[asdu.InfoObjAddr]float64{},
		at:     map[asdu.InfoObjAddr]time.Time{},
	}
}

// Start 后台连接。连不上会由库自己重连，不阻塞装配。
func (d *Device) Start() {
	d.once.Do(func() {
		opt := cs104.NewOption()
		opt.SetParams(defaultParams)
		addr := d.ctx.Address
		if addr == "" {
			addr = "127.0.0.1:2404"
		}
		if err := opt.AddRemoteServer(addr); err != nil {
			log.Errorf("iec104 %s 地址无效 %q: %v", d.id, addr, err)
			return
		}

		cli := cs104.NewClient(&handler{d: d}, opt)
		cli.SetOnConnectHandler(func(c *cs104.Client) {
			atomic.StoreInt32(&d.state, 1)
			log.Infof("iec104 %s 已连接 %s，发送 STARTDT", d.id, addr)
			c.SendStartDt()
			// 连上先总召唤一次，把当前值拉过来
			go func() {
				time.Sleep(500 * time.Millisecond)
				_ = asdu.InterrogationCmd(c, asdu.CauseOfTransmission{Cause: asdu.Activation},
					asdu.CommonAddr(1), asdu.QOIStation)
			}()
		})
		cli.SetConnectionLostHandler(func(*cs104.Client) {
			atomic.StoreInt32(&d.state, 0)
			log.Warnf("iec104 %s 连接断开", d.id)
		})

		d.cli = cli
		if err := cli.Start(); err != nil {
			log.Errorf("iec104 %s 连接失败: %v", d.id, err)
			return
		}
		go d.keepAlive()
	})
}

// keepAlive 定期总召唤刷新缓存。
//
// 104 的自发上送只在变化时发，装置刚上线时可能长时间没变化；
// 定时召唤可以保证缓存不会长期为空。
func (d *Device) keepAlive() {
	t := time.NewTicker(60 * time.Second)
	defer t.Stop()
	for range t.C {
		if atomic.LoadInt32(&d.state) != 1 || d.cli == nil {
			continue
		}
		_ = asdu.InterrogationCmd(d.cli, asdu.CauseOfTransmission{Cause: asdu.Activation},
			asdu.CommonAddr(1), asdu.QOIStation)
	}
}

// ID implements trcb.Device.
func (d *Device) ID() string { return d.id }

// GetState implements trcb.Device.
func (d *Device) GetState() int32 { return atomic.LoadInt32(&d.state) }

// SetInterval 104 的值是装置推上来的，采集间隔只影响缓存读取节奏。
func (d *Device) SetInterval(uint64) {}

// Close implements trcb.Device.
func (d *Device) Close() {
	if d.cli != nil {
		_ = d.cli.Close()
	}
}

// Push 读或写点位。
func (d *Device) Push(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	if lf == nil {
		return nil, errors.New("nil frame")
	}
	switch lf.Cmd {
	case trcb.Read:
		return d.read(lf), nil
	case trcb.Write:
		return d.write(lf), nil
	default:
		return nil, errors.New("iec104: 不支持的指令")
	}
}

func (d *Device) read(lf *trcb.LogicFrame) *trcb.LogicFrame {
	out := make([]trcb.Point, 0, len(lf.Points))
	now := time.Now()

	d.mu.RLock()
	defer d.mu.RUnlock()

	for _, p := range lf.Points {
		ioa, _, err := ParseAddressEx(p.Address)
		if err != nil {
			p.Code, p.StrValue = 1, err.Error()
			out = append(out, p)
			continue
		}
		v, ok := d.values[ioa]
		if !ok {
			p.Code, p.StrValue = 1, "尚无数据"
			out = append(out, p)
			continue
		}
		// 超过 5 分钟没更新视为陈旧，但保留最后已知值
		if at, ok := d.at[ioa]; ok && now.Sub(at) > 5*time.Minute {
			p.Code = 1
		}
		p.Value = v * p.Rate
		p.StrValue = strconv.FormatFloat(p.Value, 'f', -1, 64)
		out = append(out, p)
	}
	return &trcb.LogicFrame{Cmd: trcb.Read, Points: out, PayLoad: "ok"}
}

func (d *Device) write(lf *trcb.LogicFrame) *trcb.LogicFrame {
	out := make([]trcb.Point, 0, len(lf.Points))
	for _, p := range lf.Points {
		ioa, ct, err := ParseAddressEx(p.Address)
		if err != nil {
			p.Code, p.StrValue = 1, err.Error()
			out = append(out, p)
			continue
		}
		if err := d.sendCommand(ioa, ct, p.Value); err != nil {
			p.Code, p.StrValue = 1, err.Error()
		} else {
			p.StrValue = "ok"
		}
		out = append(out, p)
	}
	return &trcb.LogicFrame{Cmd: trcb.Write, Points: out}
}

// sendCommand 按点位声明的命令类型下发。
//
// 单命令/双命令/步调节按"值是否非零"决定分合或升降；
// 设定值类直接把数值送出去。类型写错的报文会被装置拒绝，
// 所以这里按地址里声明的类型严格分派，而不是一律发单命令。
func (d *Device) sendCommand(ioa asdu.InfoObjAddr, ct CommandType, v float64) error {
	if d.cli == nil || atomic.LoadInt32(&d.state) != 1 {
		return errors.New("iec104 未连接")
	}
	coa := asdu.CauseOfTransmission{Cause: asdu.Activation}
	ca := asdu.CommonAddr(1)
	qoc := asdu.QualifierOfCommand{Qual: asdu.QOCShortPulseDuration}

	switch ct.Kind {
	case "setpoint":
		switch ct.TypeID {
		case asdu.C_SE_NC_1:
			return asdu.SetpointCmdFloat(d.cli, ct.TypeID, coa, ca, asdu.SetpointCommandFloatInfo{
				Ioa: ioa, Value: float32(v), Qos: asdu.QualifierOfSetpointCmd{},
			})
		case asdu.C_SE_NB_1:
			return asdu.SetpointCmdScaled(d.cli, ct.TypeID, coa, ca, asdu.SetpointCommandScaledInfo{
				Ioa: ioa, Value: int16(v), Qos: asdu.QualifierOfSetpointCmd{},
			})
		default:
			return asdu.SetpointCmdNormal(d.cli, ct.TypeID, coa, ca, asdu.SetpointCommandNormalInfo{
				Ioa: ioa, Value: asdu.Normalize(int16(v * 32767)), Qos: asdu.QualifierOfSetpointCmd{},
			})
		}

	case "step":
		step := asdu.SCOStepUP
		if v <= 0 {
			step = asdu.SCOStepDown
		}
		return asdu.StepCmd(d.cli, ct.TypeID, coa, ca, asdu.StepCommandInfo{Ioa: ioa, Value: step, Qoc: qoc})

	default: // sc / dc 与其它按分合处理
		if ct.TypeID == asdu.C_DC_NA_1 {
			dc := asdu.DCOOff
			if v != 0 {
				dc = asdu.DCOOn
			}
			return asdu.DoubleCmd(d.cli, ct.TypeID, coa, ca, asdu.DoubleCommandInfo{Ioa: ioa, Value: dc, Qoc: qoc})
		}
		return asdu.SingleCmd(d.cli, ct.TypeID, coa, ca,
			asdu.SingleCommandInfo{Ioa: ioa, Value: v != 0, Qoc: qoc})
	}
}

// setValue 收到上送时更新缓存。
func (d *Device) setValue(ioa asdu.InfoObjAddr, v float64) {
	d.mu.Lock()
	d.values[ioa] = v
	d.at[ioa] = time.Now()
	d.mu.Unlock()
}

// ParseAddress 解析点位地址。
//
//	"16385"      信息对象地址，默认按遥测浮点处理
//	"16385!13"   显式指定类型标识（当前仅用于文档与校验）
func ParseAddress(addr string) (asdu.InfoObjAddr, error) {
	s := strings.TrimSpace(addr)
	if s == "" {
		return 0, errors.New("地址为空")
	}
	if i := strings.Index(s, "!"); i >= 0 {
		s = s[:i]
	}
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("信息对象地址无效: %q", addr)
	}
	if n == 0 {
		return 0, errors.New("信息对象地址不能为 0")
	}
	return asdu.InfoObjAddr(n), nil
}

// handler 处理装置上送的 ASDU。
type handler struct{ d *Device }

func (h *handler) InterrogationHandler(_ asdu.Connect, pkt *asdu.ASDU) error {
	h.store(pkt)
	return nil
}

func (h *handler) ASDUHandler(_ asdu.Connect, pkt *asdu.ASDU) error {
	h.store(pkt)
	return nil
}

// store 按类型把信息体写进缓存。
func (h *handler) store(pkt *asdu.ASDU) {
	switch pkt.Type {
	case asdu.M_ME_NC_1, asdu.M_ME_TC_1, asdu.M_ME_TF_1:
		for _, v := range pkt.GetMeasuredValueFloat() {
			h.d.setValue(v.Ioa, float64(v.Value))
		}
	case asdu.M_ME_NA_1, asdu.M_ME_ND_1:
		for _, v := range pkt.GetMeasuredValueNormal() {
			h.d.setValue(v.Ioa, float64(v.Value))
		}
	case asdu.M_ME_NB_1:
		for _, v := range pkt.GetMeasuredValueScaled() {
			h.d.setValue(v.Ioa, float64(v.Value))
		}
	case asdu.M_SP_NA_1:
		for _, v := range pkt.GetSinglePoint() {
			val := 0.0
			if v.Value {
				val = 1
			}
			h.d.setValue(v.Ioa, val)
		}
	}
}

func (h *handler) CounterInterrogationHandler(asdu.Connect, *asdu.ASDU) error { return nil }
func (h *handler) ReadHandler(asdu.Connect, *asdu.ASDU) error                 { return nil }
func (h *handler) TestCommandHandler(asdu.Connect, *asdu.ASDU) error          { return nil }
func (h *handler) ClockSyncHandler(asdu.Connect, *asdu.ASDU) error            { return nil }
func (h *handler) ResetProcessHandler(asdu.Connect, *asdu.ASDU) error         { return nil }
func (h *handler) DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU) error     { return nil }

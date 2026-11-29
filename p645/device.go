package p645

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"trcb"
	"trcb/logger"
	"trcb/tcp"
	"trcb/tcp/decoder"
)

var _ trcb.Device = (*Device)(nil)
var log = logger.WithField("🚀", "645-2007")

func (d *Device) SetInterval(delay uint64) {
	d.ctx.Delay = int64(delay)
}
func init() {
	registerProtocolMeta()
	trcb.Registration("645", func(id string, ctx trcb.DialerContext) trcb.Device {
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

// 645 驱动
type Device struct {
	sync.Mutex
	trcb.Client
	id  string
	ctx trcb.DialerContext
}

// 645启动器 自动跳过不是启动符的报文 避免前导符错误
func NewDeviceWithCtx(ctx trcb.DialerContext, Id string) *Device {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return &decoder.PrefixConn{Conn: decoder.NewLengthFieldBasedConn(rawConn, 9, 255, 1, 2, 0, binary.BigEndian), Start: 0x68}
	})
	return &Device{Client: cli, ctx: ctx, id: Id}
}

// ID implements trcb.Device.
func (d *Device) ID() string {
	return d.id
}

// 采用更加激进的锁
func (d *Device) Push(f *trcb.LogicFrame) (*trcb.LogicFrame, error) {

	switch f.Cmd {
	case trcb.Write:
		return d.doWrite(f)
	default:
		return d.doRead(f)
	}
}
func (d *Device) doRead(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	result := []trcb.Point{}
	for _, p645 := range lf.Points {
		deviceId, pointId := getDeviceMs(&p645)
		fe := lf.Meta["fe"]
		p := ReadRequest(NewAddress(deviceId, LittleEndian), int32(pointId))

		bf := bytes.NewBuffer(make([]byte, 0))
		if fe != "" {
			pre, err := hex.DecodeString(lf.Meta["fe"])
			if err != nil {
				return nil, err
			}
			bf.Write(pre)
		}
		if err := p.Encode(bf); err != nil {
			return nil, err
		}

		val, err := d.sendAndRead645(bf.Bytes(), hex.EncodeToString(Int2bytes(int32(pointId))))
		if p645.Rate == 0 {
			p645.Rate = 1
		}
		if err == nil {
			result = append(result, trcb.Point{ID: p645.ID, Name: p645.Name, Address: p645.Address, Rate: p645.Rate, Value: val * p645.Rate, Symbol: p645.Symbol, Max: p645.Max, Min: p645.Min, Step: p645.Step})
		}
		if err != nil {
			log.Errorf(err.Error())
		}
	}
	return &trcb.LogicFrame{Cmd: trcb.Read, PayLoad: lf.PayLoad, Points: result}, nil
}
func (d *Device) doWrite(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	result := []trcb.Point{}
	for _, p645 := range lf.Points {
		deviceId, pointId := getDeviceMs(&p645)
		pwd, err := strconv.ParseInt(lf.Meta["pwd"], 16, 64)
		if err != nil {
			logger.Debugf("类型转换错误 [%v]", err)
			return nil, err
		}
		qt, err := strconv.ParseInt(lf.Meta["op"], 16, 64)
		if err != nil {
			logger.Debugf("类型转换错误 [%v]", err)
			return nil, err
		}
		pre, err := hex.DecodeString(lf.Meta["fe"])
		if err != nil {
			return nil, err
		}
		var p *Protocol
		switch p645.Type {
		case trcb.Uint8:
			p = WriteRequest(NewAddress(deviceId, LittleEndian), int32(pointId), []byte{byte(p645.Value)}, uint32(pwd), uint32(qt))
		case trcb.Uint32:
			content := make([]byte, 4)
			binary.BigEndian.PutUint32(content, uint32(p645.Value))
			p = WriteRequest(NewAddress(deviceId, LittleEndian), int32(pointId), content, uint32(pwd), uint32(qt))
		default:
			p = WriteRequest(NewAddress(deviceId, LittleEndian), int32(pointId), []byte{byte(p645.Value)}, uint32(pwd), uint32(qt))
		}

		bf := bytes.NewBuffer(make([]byte, 0))
		bf.Write(pre)
		if err := p.Encode(bf); err != nil {
			return nil, err
		}
		_, err = d.sendAndRead645(bf.Bytes(), "")
		if p645.Rate == 0 {
			p645.Rate = 1
		}
		if err == nil {
			var resPoint trcb.Point
			trcb.CopyWithStrValue(resPoint, p645, "ok")
			result = append(result, resPoint)
		}
	}
	return &trcb.LogicFrame{Cmd: trcb.Write, PayLoad: lf.PayLoad, Points: result}, nil
}

func (d *Device) sendAndRead645(data []byte, expDataType string) (float64, error) {
	d.Lock()
	defer d.Unlock()
	_ = d.Connect(d.ctx)
	conn := d.GetConn()
	if conn == nil {
		return 0, errors.New("no conn")
	}

	d.GetConn().Flush()
	log.Debugf("645 send [%x]", data)
	err := d.Send(data)
	if err != nil {
		d.Close()
		log.Errorf(err.Error())
		return 0, err
	}
	// 给串口反应的时间
	time.Sleep(time.Duration(d.ctx.Delay) * time.Millisecond)
	f, err := d.Read()
	if err != nil {
		d.Close()
		log.Errorf(err.Error())
		return 0, err
	}
	content := f.GetPayload()
	// 添加cs 校验
	var cs uint8
	for _, v := range content[:len(content)-2] {
		cs += v
	}
	if cs != content[len(content)-2] {
		return 0, errors.New("cs errors")
	}

	log.Debugf("645 read [%x]", content)
	p, err := Decode(bytes.NewBuffer(content))
	if err != nil {
		log.Errorf(err.Error())
		return 0, err
	}
	if read, ok := p.Data.(*ReadData); ok {
		if expDataType != "" {
			for i, j := 0, len(read.dataType)-1; i < j; i, j = i+1, j-1 {
				read.dataType[j], read.dataType[i] = read.dataType[i], read.dataType[j]
			}
			if hex.EncodeToString(read.dataType) != expDataType {
				return 0, errors.New(fmt.Sprintf("exp %s but got %s", expDataType, read.GetDataTypeStr()))
			}
		}
		str := read.GetValue()
		val, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			log.Errorf(err.Error())
			return 0, err
		}
		return float64(val), nil
	} else {
		return 0, errors.New("no exp value")
	}
}

// get meta from address
func getDeviceMs(p *trcb.Point) (deviceId string, pointId int64) {
	str := strings.Split(p.Address, "!")
	if len(str) < 2 {
		return "", 0
	}
	point, err := strconv.ParseInt(str[1], 16, 64)
	if err != nil {
		log.Errorf(err.Error())
		return "", 0
	}
	return str[0], point
}

// 地址格式：deviceId!pointIdHex
// 与 getDeviceMs 的解析保持一致（str[1] 按 16 进制解析）。
func registerProtocolMeta() {
	trcb.RegisterProtocolMeta(trcb.ProtocolMeta{
		Name: "645",
		Address: trcb.AddressSchema{
			Title:     "DL/T645 地址",
			Example:   "1!040F0102",
			Template:  "{deviceId}!{pointId}",
			Separator: "!",
			Fields: []trcb.AddressField{
				{Key: "deviceId", Label: "表计地址", Type: "text", Required: true, Default: "1", Hint: "通讯地址，如 1 或 12 位 BCD"},
				{Key: "pointId", Label: "数据项标识", Type: "text", Required: true, Hint: "4 字节十六进制，如 040F0102"},
			},
		},
		// 写帧参数：deviceModel.Write 会把模型元数据合并进 LogicFrame.Meta，
		// 驱动在写时从这里读取。
		ModelMeta: []trcb.MetaField{
			{Key: "fe", Label: "前导 FE", Type: "text", Hint: "十六进制，可选。写帧前的前导字节。"},
			{Key: "pwd", Label: "写密码", Type: "text", Hint: "十六进制，如 00000000。"},
			{Key: "op", Label: "操作码", Type: "text", Hint: "十六进制，如 00000000。"},
		},
	})
}

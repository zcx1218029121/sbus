package p645

import (
	"bytes"
	"encoding/binary"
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

func init() {
	trcb.Registration("645", func(id, address string) trcb.Device {
		return NewDeviceWithAddress(address, id)
	})
}

// 645 驱动
type Device struct {
	sync.Mutex
	trcb.Client
	id      string
	address string
}

// 645启动器
func NewDeviceWithAddress(address string, Id string) *Device {
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 9, 255, 1, 2, 0, binary.BigEndian)
	})
	_ = cli.Connect(address)
	return &Device{Client: cli, address: address, id: Id}
}

// ID implements trcb.Device.
func (d *Device) ID() string {
	return d.id
}

// Push implements trcb.Device.
func (d *Device) Push(f *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	// 串口 睡眠时间
	// 不抱着锁睡
	time.Sleep(100 * time.Millisecond)
	d.Lock()
	defer d.Unlock()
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
		p := ReadRequest(NewAddress(deviceId, LittleEndian), int32(pointId))
		bf := bytes.NewBuffer(make([]byte, 0))
		if err := p.Encode(bf); err != nil {
			return nil, err
		}
		val, err := d.sendAmdRead645(bf.Bytes())
		if p645.Rate == 0 {
			p645.Rate = 1
		}
		if err == nil {
			result = append(result, trcb.Point{ID: p645.ID, Name: p645.Name, Address: p645.Address, Rate: p645.Rate, Value: val * p645.Rate, Symbol: p645.Symbol})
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
		p := WriteRequest(NewAddress(deviceId, LittleEndian), int32(pointId), []byte{byte(p645.Value)}, uint32(pwd), uint32(qt))
		bf := bytes.NewBuffer(make([]byte, 0))
		if err := p.Encode(bf); err != nil {
			return nil, err
		}
		_, err = d.sendAmdRead645(bf.Bytes())
		if p645.Rate == 0 {
			p645.Rate = 1
		}
		if err == nil {
			result = append(result, trcb.Point{ID: p645.ID, Name: p645.Name, StrValue: "ok", Address: p645.Address, Rate: p645.Rate, Value: 0, Symbol: p645.Symbol})
		}
	}
	return &trcb.LogicFrame{Cmd: trcb.Write, PayLoad: lf.PayLoad, Points: result}, nil
}

// 发送并读取报文
func (d *Device) sendAmdRead645(data []byte) (float64, error) {
	log.Debugf("645 send [%x]", data)
	err := d.Send(data)
	if err != nil {
		d.Close()
		log.Errorf(err.Error())
		return 0, err
	}
	f, err := d.Read()
	if err != nil {
		d.Close()
		log.Errorf(err.Error())
		return 0, err
	}
	log.Debugf("645 read [%x]", f.GetPayload())
	p, err := Decode(bytes.NewBuffer(f.GetPayload()))
	if err != nil {
		log.Errorf(err.Error())
		return 0, err
	}
	if read, ok := p.Data.(*ReadData); ok {
		str := read.GetValue()
		val, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			log.Errorf(err.Error())
			return 0, err
		}
		return float64(val), nil
	}
	return 0, nil
}

// 解析数据获取设备id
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

func reverseAndConvert(input string) string {
	var reversed strings.Builder
	for i := len(input) - 2; i >= 0; i -= 2 {
		byteStr := input[i : i+2]
		reversed.WriteString(reverseByte(byteStr))
	}
	return reversed.String()
}

func reverseByte(byteStr string) string {
	return byteStr[2:] + byteStr[:2]
}

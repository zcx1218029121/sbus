package p645

import (
	"bytes"
	"encoding/binary"
	"math"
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
	return d.ID()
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
		valueBytes := make([]byte, 0)
		binary.LittleEndian.PutUint64(valueBytes, math.Float64bits(p645.Value))
		p := WriteRequest(NewAddress(deviceId, BigEndian), int32(pointId), valueBytes, 0000000, 1)
		bf := bytes.NewBuffer(make([]byte, 0))
		if err := p.Encode(bf); err != nil {
			return nil, err
		}
		val, err := d.sendAmdRead645(bf.Bytes())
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
		valueBytes := make([]byte, 0)
		binary.LittleEndian.PutUint64(valueBytes, math.Float64bits(p645.Value))
		p := WriteRequest(NewAddress(deviceId, BigEndian), int32(pointId), valueBytes, 0000000, 1)
		bf := bytes.NewBuffer(make([]byte, 0))
		if err := p.Encode(bf); err != nil {
			return nil, err
		}
		val, err := d.sendAmdRead645(bf.Bytes())
		if err == nil {
			result = append(result, trcb.Point{ID: p645.ID, Name: p645.Name, Address: p645.Address, Rate: p645.Rate, Value: val * p645.Rate, Symbol: p645.Symbol})
		}
	}
	return &trcb.LogicFrame{Cmd: trcb.Read, PayLoad: lf.PayLoad, Points: result}, nil
}

// 发送并读取报文
func (d *Device) sendAmdRead645(data []byte) (float64, error) {
	log.Debugf("645 send [%x]", data)
	err := d.Send(data)
	if err != nil {
		d.Close()
		log.Errorf(err.Error())
		return 0.0, err
	}
	f, err := d.Read()
	if err != nil {
		d.Close()
		log.Errorf(err.Error())
		return 0.0, err
	}
	log.Debugf("645 read [%x]", f.GetPayload())
	p, err := Decode(bytes.NewBuffer(f.GetPayload()))
	if err != nil {
		log.Errorf(err.Error())
		return 0.0, err
	}
	str := p.Data.(*ReadData).GetValue()
	val, err := strconv.ParseFloat(str, 64)
	if err != nil {
		log.Errorf(err.Error())
		return 0.0, err
	}
	return val, nil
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

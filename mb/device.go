package mb

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"trcb"
	"trcb/logger"
)

var log = logger.WithField("🚀", "modbus")
var _ trcb.Device = (*Device)(nil)

// Modbus 设备封装
type Device struct {
	sync.Mutex
	// tcp 连接
	trcb.Client
	// 设备模型  不支持热重载 点位读取 会根据请求 自动排序分组成pointGroup 对象 目前只支持 word 类型
	Model      trcb.Model
	pointGroup map[byte][]*Group
	pointMap   map[string]trcb.Point
}

// 创建modbus 启动
func NewDevice(cli trcb.Client, md trcb.Model) *Device {
	pg := Groups(md)

	pm := make(map[string]trcb.Point)
	for _, p := range md.Points {
		pm[p.ID] = p
	}
	return &Device{Client: cli, Model: md, pointGroup: pg, pointMap: pm}
}

func (d *Device) Push(lf *trcb.LogicFrame) (*trcb.LogicFrame, error) {
	d.Lock()
	defer d.Unlock()
	if lf.Cmd != trcb.Write {
		return nil, errors.New("no Supported Cmd")
	}

	resp := []trcb.Point{}
	for _, p := range lf.Points {
		if p.ID != "" {
			p.Address = d.pointMap[p.ID].Address
		} else {
			if p.Address == "" {
				return nil, errors.New("id or address cant be nil")
			}
		}

		data, err := buildWriteRequest(p)
		if err != nil {
			return nil, err
		}
		err = d.Send(data)
		log.Debugf("send [%x]", data)
		if err != nil {
			return nil, err
		}
		f := make([]byte, 8)
		err = d.ReadRaw(f)
		if err != nil {
			log.Error(err.Error())
			return nil, err
		}
		frame := f
		log.Debugf("read [%x]", f)
		paload := frame[3:]
		crc, expect := CRC16(frame[:len(frame)-2]), binary.LittleEndian.Uint16(paload[len(paload)-2:])
		if crc != expect {
			log.Errorf("crc error")
			return nil, err
		}

		resp = append(resp, trcb.Point{ID: p.ID, Name: p.Name, Rate: p.Rate, StrValue: "ok"})
	}

	// 目前只支持处理一条
	return &trcb.LogicFrame{Cmd: trcb.Write, Points: resp}, nil
}

// ReadLoop implements trcb.Device.
func (d *Device) ReadLoop() error {
	for {
		result := []trcb.Point{}
		for _, v := range d.pointGroup {
			time.Sleep(500 * time.Millisecond)
			func() {
				d.Lock()
				defer d.Unlock()
				for _, g := range v {
					data, err := buildRequest(g)
					if err != nil {
						log.Error(err.Error())
						continue
					}
					log.Debugf("send [%x]", data)
					err = d.Send(data)
					if err != nil {
						log.Error(err.Error())
						continue
					}
					f, err := d.Read()
					if err != nil {
						log.Error(err.Error())
						continue
					}
					log.Debugf("read [%x]", f.GetPayload())
					frame := f.GetPayload()
					paload := frame[3:]
					crc, expect := CRC16(frame[:len(frame)-2]), binary.LittleEndian.Uint16(paload[len(paload)-2:])
					if crc != expect {
						log.Errorf("crc error")
						continue
					}
					uword := bytes2Uint16(paload[:len(paload)-2])
					if len(uword) != len(g.Mp) {
						log.Errorf("size error")
						continue
					}
					for i, mp := range g.Mp {
						if mp.Rate == 0 {
							mp.Rate = 1
						}
						result = append(result, trcb.Point{ID: mp.ID, Name: mp.Name, Address: mp.Address, Rate: mp.Rate, Value: float64(uword[i]) * mp.Rate})
					}

				}
			}()

		}
		data, _ := json.Marshal(&result)
		println(string(data))
	}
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
func GroupsBySid(md trcb.Model) map[byte][]*modbusPoint {
	sgroup := make(map[byte][]*modbusPoint)
	for _, p := range md.Points {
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
func Groups(md trcb.Model) map[byte][]*Group {
	sps := GroupsBySid(md)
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

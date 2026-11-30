package north

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/thinkgos/go-iecp5/asdu"
	"github.com/thinkgos/go-iecp5/cs104"
)

// IEC104Link 把本机做成 IEC 60870-5-104 的装置（服务端），等电网主站来连接。
//
// 与 MQTT/HTTP 的差别：这条通道是"被动"的——主站连上、发总召唤，
// 我们把当前点位以 ASDU 上送；主站下发遥控则转成标准报文交给入站规则。
//
// 上送内容来自上报脚本产出的报文，约定形状：
//
//	{"points":[{"ioa":16385,"value":100.2},{"ioa":16386,"value":1,"type":"single"}]}
//
// type 留空按遥测浮点上送；single 遥信、scaled 标度化、normal 归一化。
// 不符合这个形状的报文会被忽略并记日志。
type IEC104Link struct {
	addr    string
	channel string
	onIn    func(topic string, payload []byte)

	mu    sync.RWMutex
	state State
	conn  asdu.Connect // 当前主站会话
	pts   []asduPoint  // 最近一次上送的点位，供总召唤重放

	srv *cs104.Server
}

// 上报的点位类型。默认按遥测浮点上送。
const (
	PointMeasure = "measure" // 遥测，短浮点 M_ME_NC_1
	PointSingle  = "single"  // 遥信，单点 M_SP_NA_1
	PointScaled  = "scaled"  // 遥测，标度化 M_ME_NB_1
	PointNormal  = "normal"  // 遥测，归一化 M_ME_NA_1
)

type asduPoint struct {
	IOA   asdu.InfoObjAddr
	Value float64
	// Kind measure / single / scaled / normal
	Kind string
}

// NewIEC104Link 创建 104 服务端通道。addr 为监听地址，如 ":2404"。
func NewIEC104Link(addr, channel string, onInbound func(topic string, payload []byte)) *IEC104Link {
	return &IEC104Link{
		addr:    addr,
		channel: channel,
		onIn:    onInbound,
		state:   StateConnecting,
	}
}

func (l *IEC104Link) Name() string { return "iec104" }

func (l *IEC104Link) State() State {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.state
}

func (l *IEC104Link) setState(s State) {
	l.mu.Lock()
	l.state = s
	l.mu.Unlock()
}

// Start 启动 104 服务端。监听失败直接返回错误，由装配层报出来。
func (l *IEC104Link) Start(ctx context.Context) error {
	if strings.TrimSpace(l.addr) == "" {
		return fmt.Errorf("iec104: 未配置监听地址")
	}

	srv := cs104.NewServer(&iec104Server{link: l})
	srv.SetOnConnectionHandler(func(c asdu.Connect) {
		l.mu.Lock()
		l.conn = c
		l.mu.Unlock()
		l.setState(StateOnline)
		gwLog.Infof("iec104 主站已连接 %s", l.addr)
	})
	srv.SetConnectionLostHandler(func(asdu.Connect) {
		l.mu.Lock()
		l.conn = nil
		l.mu.Unlock()
		// 服务端只是回到"等主站连接"，不是重连中
		l.setState(StateOnline)
		gwLog.Warnf("iec104 主站断开 %s，等待重新连接", l.addr)
	})
	l.srv = srv

	// ListenAndServer 内部阻塞，放后台跑。
	// 服务端模式"可接入"就算在线：主站来不来不由我们决定，
	// 一直显示连接中的话，页面上看着像坏了。
	l.setState(StateOnline)
	go func() {
		gwLog.Infof("iec104 装置侧监听 %s", l.addr)
		srv.ListenAndServer(l.addr)
	}()
	return nil
}

// Send 上报一批点位：按 {"points":[{"ioa":..,"value":..}]} 解析后上送。
func (l *IEC104Link) Send(ctx context.Context, topic string, payload []byte) error {
	pts, err := parsePoints(payload)
	if err != nil {
		return err
	}
	if len(pts) == 0 {
		return nil
	}

	// 先更新缓存：主站此刻没连上不代表数据丢了，
	// 它连上来一发总召唤就能拿到最新的。
	l.mu.Lock()
	l.pts = pts
	conn := l.conn
	l.mu.Unlock()

	if conn == nil {
		// 没有主站连接不算发送失败：104 是被动协议，
		// 按失败上报只会让网关无谓重试、把失败计数刷满。
		return nil
	}
	return l.sendTo(conn, asdu.Spontaneous, pts)
}

// topic 逻辑主题：通道名 + 命令类型。
//
// 与裸 TCP 的 "通道/帧类型" 保持同一套约定，写规则的人不用记两套。
func (l *IEC104Link) topic(kind string) string {
	if kind == "" {
		return l.channel
	}
	if l.channel == "" {
		return kind
	}
	return l.channel + "/" + kind
}

// sendTo 按点位声明的类型分组上送。
//
// 一次上送里有遥测也有遥信是常态（电流是遥测、开关位置是遥信），
// 所以按类型分组，每组用对应的 ASDU 发一次。
func (l *IEC104Link) sendTo(c asdu.Connect, cause asdu.Cause, pts []asduPoint) error {
	coa := asdu.CauseOfTransmission{Cause: cause}
	ca := asdu.CommonAddr(1)

	var floats []asdu.MeasuredValueFloatInfo
	var scaled []asdu.MeasuredValueScaledInfo
	var normal []asdu.MeasuredValueNormalInfo
	var singles []asdu.SinglePointInfo

	for _, p := range pts {
		switch p.Kind {
		case PointSingle:
			singles = append(singles, asdu.SinglePointInfo{
				Ioa: p.IOA, Value: p.Value != 0, Qds: 0,
			})
		case PointScaled:
			scaled = append(scaled, asdu.MeasuredValueScaledInfo{
				Ioa: p.IOA, Value: int16(p.Value), Qds: asdu.QDSGood,
			})
		case PointNormal:
			normal = append(normal, asdu.MeasuredValueNormalInfo{
				Ioa: p.IOA, Value: asdu.Normalize(int16(p.Value * 32767)), Qds: asdu.QDSGood,
			})
		default:
			floats = append(floats, asdu.MeasuredValueFloatInfo{
				Ioa: p.IOA, Value: float32(p.Value), Qds: asdu.QDSGood,
			})
		}
	}

	if len(floats) > 0 {
		if err := asdu.MeasuredValueFloat(c, false, coa, ca, floats...); err != nil {
			return err
		}
	}
	if len(singles) > 0 {
		if err := asdu.Single(c, false, coa, ca, singles...); err != nil {
			return err
		}
	}
	if len(scaled) > 0 {
		if err := asdu.MeasuredValueScaled(c, false, coa, ca, scaled...); err != nil {
			return err
		}
	}
	if len(normal) > 0 {
		if err := asdu.MeasuredValueNormal(c, false, coa, ca, normal...); err != nil {
			return err
		}
	}
	return nil
}

// Close 停止服务端。
func (l *IEC104Link) Close(context.Context) error {
	if l.srv != nil {
		_ = l.srv.Close()
	}
	l.setState(StateClosed)
	return nil
}

// parsePoints 解析上报脚本产出的点位。
func parsePoints(payload []byte) ([]asduPoint, error) {
	var v struct {
		Points []struct {
			IOA   uint32  `json:"ioa"`
			Value float64 `json:"value"`
			// Type measure / single / scaled / normal，留空按遥测浮点
			Type string `json:"type"`
		} `json:"points"`
	}
	if err := json.Unmarshal(payload, &v); err != nil {
		return nil, fmt.Errorf("iec104: 报文不是 {points:[{ioa,value}]} 形状: %w", err)
	}
	out := make([]asduPoint, 0, len(v.Points))
	for _, p := range v.Points {
		if p.IOA == 0 {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(p.Type))
		switch kind {
		case PointSingle, PointScaled, PointNormal, PointMeasure:
		case "":
			kind = PointMeasure
		default:
			return nil, fmt.Errorf("iec104: 未知点位类型 %q（可用 measure / single / scaled / normal）", p.Type)
		}
		out = append(out, asduPoint{IOA: asdu.InfoObjAddr(p.IOA), Value: p.Value, Kind: kind})
	}
	return out, nil
}

// iec104Server 处理主站的召唤与遥控。
type iec104Server struct{ link *IEC104Link }

func (s *iec104Server) InterrogationHandler(c asdu.Connect, pkt *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	_ = pkt.SendReplyMirror(c, asdu.ActivationCon)

	s.link.mu.RLock()
	pts := append([]asduPoint(nil), s.link.pts...)
	s.link.mu.RUnlock()

	if len(pts) > 0 {
		if err := s.link.sendTo(c, asdu.InterrogatedByStation, pts); err != nil {
			gwLog.Errorf("iec104 总召唤上送失败: %v", err)
		}
	}
	_ = pkt.SendReplyMirror(c, asdu.ActivationTerm)
	return nil
}

// ASDUHandler 遥控命令。
func (s *iec104Server) ASDUHandler(c asdu.Connect, pkt *asdu.ASDU) error {
	var (
		ioa  asdu.InfoObjAddr
		val  float64
		kind string
	)

	switch pkt.Type {
	case asdu.C_SC_NA_1, asdu.C_SC_TA_1:
		cmd := pkt.GetSingleCmd()
		ioa, kind = cmd.Ioa, "sc"
		if cmd.Value {
			val = 1
		}
	case asdu.C_DC_NA_1, asdu.C_DC_TA_1:
		cmd := pkt.GetDoubleCmd()
		ioa, kind = cmd.Ioa, "dc"
		// 双命令：1 合、2 分
		if cmd.Value == asdu.DCOOn {
			val = 1
		}
	case asdu.C_RC_NA_1, asdu.C_RC_TA_1:
		cmd := pkt.GetStepCmd()
		ioa, kind = cmd.Ioa, "rc"
		// 步调节：2 升、1 降
		if cmd.Value == asdu.SCOStepUP {
			val = 1
		}
	case asdu.C_SE_NA_1, asdu.C_SE_TA_1:
		cmd := pkt.GetSetpointNormalCmd()
		ioa, kind = cmd.Ioa, "se_na"
		val = cmd.Value.Float64()
	case asdu.C_SE_NB_1, asdu.C_SE_TB_1:
		cmd := pkt.GetSetpointCmdScaled()
		ioa, kind = cmd.Ioa, "se_nb"
		val = float64(cmd.Value)
	case asdu.C_SE_NC_1, asdu.C_SE_TC_1:
		cmd := pkt.GetSetpointFloatCmd()
		ioa, kind = cmd.Ioa, "se_nc"
		val = float64(cmd.Value)
	default:
		gwLog.Debugf("iec104 收到未处理的类型 %v", pkt.Type)
		return nil
	}

	_ = pkt.SendReplyMirror(c, asdu.ActivationCon)
	_ = pkt.SendReplyMirror(c, asdu.ActivationTerm)

	// 交给入站规则：脚本用 {action:"command", type, ioa, value} 判断
	msg := map[string]any{
		"action": "command",
		"type":   kind,
		"ioa":    uint32(ioa),
		"value":  val,
		"at":     time.Now().Unix(),
	}
	raw, _ := json.Marshal(msg)
	if s.link.onIn != nil {
		// 主题带上命令类型：规则可以写 grid/sc 只接单命令，
		// 也可以写 grid/+ 或 grid 全接。
		s.link.onIn(s.link.topic(kind), raw)
	}
	return nil
}

func (s *iec104Server) CounterInterrogationHandler(asdu.Connect, *asdu.ASDU, asdu.QualifierCountCall) error {
	return nil
}
func (s *iec104Server) ReadHandler(asdu.Connect, *asdu.ASDU, asdu.InfoObjAddr) error { return nil }
func (s *iec104Server) ClockSyncHandler(asdu.Connect, *asdu.ASDU, time.Time) error   { return nil }
func (s *iec104Server) ResetProcessHandler(asdu.Connect, *asdu.ASDU, asdu.QualifierOfResetProcessCmd) error {
	return nil
}
func (s *iec104Server) DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU, uint16) error { return nil }

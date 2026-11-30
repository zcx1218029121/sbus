// iec104rtu 把 sbus 的点位映射成 IEC 60870-5-104 的遥测/遥信，
// 充当电网主站眼里的"变电站装置"。用于联调与演示。
//
//	总召唤   收到 C_IC_NA_1 后，把 sbus 当前采集值整包上送
//	变化上送  每 change 秒把有变化的点以自发原因上送
//	遥控     收到 C_SC_NA_1/ C_DC_NA_1 后回调 sbus 触发任务
//
// 点位与信息对象地址（IOA）的映射在启动时打印，主站侧据此对表。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/thinkgos/go-iecp5/asdu"
	"github.com/thinkgos/go-iecp5/cs104"
)

const (
	commonAddr = asdu.CommonAddr(1)
)

type point struct {
	Model string
	ID    string
	IOA   asdu.InfoObjAddr
	Value float64
}

type bridge struct {
	sbus   string
	user   string
	pass   string
	change time.Duration

	mu     sync.Mutex
	sorted []point // 按 模型/点位 排序，IOA 从 16385 起
	last   map[string]float64

	cli  *http.Client
	auth string
	conn asdu.Connect
}

func main() {
	listen := flag.String("listen", ":2404", "104 监听地址")
	sbus := flag.String("sbus", "http://127.0.0.1:18470", "sbus 地址")
	user := flag.String("user", "admin", "sbus 用户名")
	pass := flag.String("pass", "admin123", "sbus 密码")
	change := flag.Duration("change", 5*time.Second, "变化上送间隔")
	cmdJob := flag.Int("job", 1, "收到遥控时触发哪个任务 ID")
	flag.Parse()

	b := &bridge{
		sbus: *sbus, user: *user, pass: *pass, change: *change,
		last: map[string]float64{},
		cli:  &http.Client{Timeout: 5 * time.Second},
	}

	if err := b.login(); err != nil {
		fmt.Println("登录 sbus 失败:", err)
		return
	}
	if err := b.loadPoints(); err != nil {
		fmt.Println("读取点位失败:", err)
		return
	}

	srv := cs104.NewServer(&handler{b: b, jobID: *cmdJob})
	srv.SetOnConnectionHandler(func(c asdu.Connect) {
		b.mu.Lock()
		b.conn = c
		b.mu.Unlock()
		remote := "unknown"
		if uc := c.UnderlyingConn(); uc != nil {
			remote = uc.RemoteAddr().String()
		}
		fmt.Println("主站已连接:", remote)
	})
	srv.SetConnectionLostHandler(func(c asdu.Connect) {
		b.mu.Lock()
		b.conn = nil
		b.mu.Unlock()
		fmt.Println("主站断开")
	})

	go b.spontaneous()

	fmt.Printf("IEC104 从站监听 %s（公共地址 %d）\n", *listen, commonAddr)
	srv.ListenAndServer(*listen)
}

type handler struct {
	b     *bridge
	jobID int
}

// InterrogationHandler 总召唤：把当前值整包上送。
func (h *handler) InterrogationHandler(c asdu.Connect, pkt *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	fmt.Printf("收到总召唤 qoi=%d\n", qoi)
	_ = pkt.SendReplyMirror(c, asdu.ActivationCon)

	pts := h.b.snapshot()
	infos := make([]asdu.MeasuredValueFloatInfo, 0, len(pts))
	for _, p := range pts {
		infos = append(infos, asdu.MeasuredValueFloatInfo{
			Ioa: p.IOA, Value: float32(p.Value), Qds: asdu.QDSGood,
		})
	}
	if len(infos) > 0 {
		if err := asdu.MeasuredValueFloat(c, false,
			asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation},
			commonAddr, infos...); err != nil {
			fmt.Println("上送失败:", err)
		}
	}
	_ = pkt.SendReplyMirror(c, asdu.ActivationTerm)
	return nil
}

// ASDUHandler 通用入口：遥控命令走这里。
func (h *handler) ASDUHandler(c asdu.Connect, pkt *asdu.ASDU) error {
	id := pkt.Type
	switch id {
	case asdu.C_SC_NA_1, asdu.C_SC_TA_1:
		cmd := pkt.GetSingleCmd()
		fmt.Printf("收到单命令 IOA=%d value=%v\n", cmd.Ioa, cmd.Value)
		_ = pkt.SendReplyMirror(c, asdu.ActivationCon)
		if cmd.Value {
			h.b.triggerJob(h.jobID, cmd.Ioa)
		}
		_ = pkt.SendReplyMirror(c, asdu.ActivationTerm)
	default:
		fmt.Printf("收到未处理的类型 %d\n", id)
	}
	return nil
}

func (h *handler) CounterInterrogationHandler(asdu.Connect, *asdu.ASDU, asdu.QualifierCountCall) error {
	return nil
}
func (h *handler) ReadHandler(asdu.Connect, *asdu.ASDU, asdu.InfoObjAddr) error { return nil }
func (h *handler) ClockSyncHandler(asdu.Connect, *asdu.ASDU, time.Time) error   { return nil }
func (h *handler) ResetProcessHandler(asdu.Connect, *asdu.ASDU, asdu.QualifierOfResetProcessCmd) error {
	return nil
}
func (h *handler) DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU, uint16) error { return nil }

// ---- sbus 侧 ----

func (b *bridge) login() error {
	body := fmt.Sprintf(`{"username":%q,"password":%q}`, b.user, b.pass)
	resp, err := b.cli.Post(b.sbus+"/api/v1/login", "application/json", strings.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("状态码 %d", resp.StatusCode)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "sbus_session" {
			b.auth = c.Name + "=" + c.Value
		}
	}
	return nil
}

func (b *bridge) get(path string) ([]byte, error) {
	req, _ := http.NewRequest(http.MethodGet, b.sbus+path, nil)
	if b.auth != "" {
		req.Header.Set("Cookie", b.auth)
	}
	resp, err := b.cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func (b *bridge) loadPoints() error {
	raw, err := b.get("/api/v1/live")
	if err != nil {
		return err
	}
	var resp struct {
		Data []struct {
			ID     string `json:"id"`
			Points []struct {
				ID    string  `json:"id"`
				Value float64 `json:"value"`
			} `json:"points"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return err
	}

	var list []point
	for _, m := range resp.Data {
		for _, p := range m.Points {
			list = append(list, point{Model: m.ID, ID: p.ID, Value: p.Value})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Model != list[j].Model {
			return list[i].Model < list[j].Model
		}
		return list[i].ID < list[j].ID
	})

	fmt.Println("点位映射（IOA 从 16385 起）:")
	for i := range list {
		list[i].IOA = asdu.InfoObjAddr(16385 + i)
		fmt.Printf("  IOA %-6d %s.%s\n", list[i].IOA, list[i].Model, list[i].ID)
	}

	b.mu.Lock()
	b.sorted = list
	b.mu.Unlock()
	return nil
}

func (b *bridge) snapshot() []point {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]point, 0, len(b.sorted))
	for _, p := range b.sorted {
		out = append(out, p)
	}
	return out
}

// refresh 从 sbus 重新取一次值。
func (b *bridge) refresh() {
	raw, err := b.get("/api/v1/live")
	if err != nil {
		return
	}
	var resp struct {
		Data []struct {
			ID     string `json:"id"`
			Points []struct {
				ID    string  `json:"id"`
				Value float64 `json:"value"`
			} `json:"points"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &resp) != nil {
		return
	}
	vals := map[string]float64{}
	for _, m := range resp.Data {
		for _, p := range m.Points {
			vals[m.ID+"."+p.ID] = p.Value
		}
	}

	b.mu.Lock()
	for i := range b.sorted {
		k := b.sorted[i].Model + "." + b.sorted[i].ID
		if v, ok := vals[k]; ok {
			b.sorted[i].Value = v
		}
	}
	b.mu.Unlock()
}

// spontaneous 变化上送：只发有变化的点，模拟电网的自发报文。
func (b *bridge) spontaneous() {
	for {
		time.Sleep(b.change)
		b.refresh()

		b.mu.Lock()
		conn := b.conn
		var changed []asdu.MeasuredValueFloatInfo
		for _, p := range b.sorted {
			k := p.Model + "." + p.ID
			if v, ok := b.last[k]; !ok || v != p.Value {
				b.last[k] = p.Value
				changed = append(changed, asdu.MeasuredValueFloatInfo{
					Ioa: p.IOA, Value: float32(p.Value), Qds: asdu.QDSGood,
				})
			}
		}
		b.mu.Unlock()

		if conn == nil || len(changed) == 0 {
			continue
		}
		if err := asdu.MeasuredValueFloat(conn, false,
			asdu.CauseOfTransmission{Cause: asdu.Spontaneous}, commonAddr, changed...); err == nil {
			fmt.Printf("自发上送 %d 个点\n", len(changed))
		}
	}
}

// triggerJob 遥控回调 sbus：执行一次任务，等同于"遥控合闸"。
func (b *bridge) triggerJob(id int, ioa asdu.InfoObjAddr) {
	url := fmt.Sprintf("%s/api/v1/jobs/%d/run", b.sbus, id)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	if b.auth != "" {
		req.Header.Set("Cookie", b.auth)
	}
	resp, err := b.cli.Do(req)
	if err != nil {
		fmt.Println("触发任务失败:", err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("遥控 IOA=%d → 触发任务 %d: %s\n", ioa, id, strings.TrimSpace(string(body)))
}

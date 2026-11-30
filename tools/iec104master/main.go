// iec104master 模拟电网调度主站：连到 104 从站（装置），总召唤收遥测，
// 再下发一条单命令（遥控），用来验证装置侧是否正确响应。
//
//	go run ./tools/iec104master -addr 127.0.0.1:2404 -cmd-ioa 16387
package main

import (
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/thinkgos/go-iecp5/asdu"
	"github.com/thinkgos/go-iecp5/cs104"
)

const commonAddr = asdu.CommonAddr(1)

type master struct {
	mu       sync.Mutex
	values   map[asdu.InfoObjAddr]float32
	cmdIOA   int
	sentCmd  bool
	received int
}

func main() {
	addr := flag.String("addr", "127.0.0.1:2404", "104 从站地址")
	cmdIOA := flag.Int("cmd-ioa", 0, "要下发单命令的信息对象地址；0 表示只召唤不遥控")
	wait := flag.Duration("wait", 8*time.Second, "运行时长")
	flag.Parse()

	m := &master{values: map[asdu.InfoObjAddr]float32{}, cmdIOA: *cmdIOA}

	opt := cs104.NewOption()
	if err := opt.AddRemoteServer(*addr); err != nil {
		fmt.Println("配置对端失败:", err)
		os.Exit(1)
	}

	cli := cs104.NewClient(m, opt)
	cli.SetOnConnectHandler(func(c *cs104.Client) {
		fmt.Println("已连接，发送 STARTDT")
		c.SendStartDt()
		go m.run(c)
	})

	fmt.Println("连接", *addr)
	if err := cli.Start(); err != nil {
		fmt.Println("连接失败:", err)
		os.Exit(1)
	}
	time.Sleep(*wait)

	m.mu.Lock()
	n, sent := len(m.values), m.sentCmd
	m.mu.Unlock()

	fmt.Println()
	fmt.Printf("总召唤收到点位: %d\n", n)
	if *cmdIOA > 0 {
		fmt.Printf("遥控已%s\n", map[bool]string{true: "下发", false: "未下发"}[sent])
	}
	if n == 0 {
		fmt.Println("结果：FAIL（没有收到遥测）")
		os.Exit(1)
	}
	fmt.Println("结果：PASS")
}

// run 连上后等协议就绪，发总召唤，再（可选）下发单命令。
func (m *master) run(c *cs104.Client) {
	time.Sleep(2 * time.Second)

	fmt.Println("发送总召唤")
	if err := asdu.InterrogationCmd(c, asdu.CauseOfTransmission{Cause: asdu.Activation},
		commonAddr, asdu.QOIStation); err != nil {
		fmt.Println("总召唤失败:", err)
	}

	if m.cmdIOA == 0 {
		return
	}

	time.Sleep(2 * time.Second)
	ioa := asdu.InfoObjAddr(m.cmdIOA)
	fmt.Printf("下发单命令 IOA=%d（合）\n", m.cmdIOA)
	if err := asdu.SingleCmd(c, asdu.C_SC_NA_1,
		asdu.CauseOfTransmission{Cause: asdu.Activation}, commonAddr,
		asdu.SingleCommandInfo{Ioa: ioa, Value: true, Qoc: asdu.QualifierOfCommand{Qual: asdu.QOCShortPulseDuration}}); err != nil {
		fmt.Println("单命令失败:", err)
		return
	}
	m.mu.Lock()
	m.sentCmd = true
	m.mu.Unlock()
}

// ---- 客户端回调 ----

func (m *master) InterrogationHandler(_ asdu.Connect, pkt *asdu.ASDU) error {
	infos := pkt.GetMeasuredValueFloat()
	if len(infos) == 0 {
		fmt.Printf("总召唤回应：原因=%v 无遥测\n", pkt.Coa.Cause)
		return nil
	}
	m.mu.Lock()
	for _, v := range infos {
		m.values[v.Ioa] = v.Value
	}
	m.mu.Unlock()

	if pkt.Coa.Cause == asdu.ActivationTerm || pkt.Coa.Cause == asdu.InterrogatedByStation {
		fmt.Printf("总召唤收到 %d 个遥测，例如 IOA=%d 值=%v\n", len(infos), infos[0].Ioa, infos[0].Value)
	}
	return nil
}

func (m *master) CounterInterrogationHandler(asdu.Connect, *asdu.ASDU) error { return nil }
func (m *master) ReadHandler(asdu.Connect, *asdu.ASDU) error                 { return nil }
func (m *master) TestCommandHandler(asdu.Connect, *asdu.ASDU) error          { return nil }
func (m *master) ClockSyncHandler(asdu.Connect, *asdu.ASDU) error            { return nil }
func (m *master) ResetProcessHandler(asdu.Connect, *asdu.ASDU) error         { return nil }
func (m *master) DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU) error     { return nil }

func (m *master) ASDUHandler(_ asdu.Connect, pkt *asdu.ASDU) error {
	switch pkt.Type {
	case asdu.M_SP_NA_1, asdu.M_SP_TA_1:
		infos := pkt.GetSinglePoint()
		for _, v := range infos {
			val := float32(0)
			if v.Value {
				val = 1
			}
			m.mu.Lock()
			m.values[v.Ioa] = val
			m.mu.Unlock()
		}
		m.mu.Lock()
		n := len(m.values)
		m.mu.Unlock()
		fmt.Printf("收到遥信 %d 个（累计 %d），原因=%v\n", len(infos), n, pkt.Coa.Cause)

	case asdu.M_ME_NB_1, asdu.M_ME_NC_1, asdu.M_ME_TC_1, asdu.M_ME_TF_1:
		infos := pkt.GetMeasuredValueFloat()
		m.mu.Lock()
		for _, v := range infos {
			m.values[v.Ioa] = v.Value
		}
		n := len(m.values)
		m.mu.Unlock()
		fmt.Printf("收到遥测 %d 个（累计 %d），原因=%v\n", len(infos), n, pkt.Coa.Cause)
	}
	return nil
}

// mockmaster 模拟主站：用长度前缀分帧 + JSON 报文，端到端验证北向四件事。
//
//	握手      连上后问候，等设备回 hello_ack（带设备编码）
//	遥控      下发指令，等设备执行完任务回来 cmd_ack（带执行结果码）
//	任务      下发"触发任务"，设备用 runJob 编排后回执
//	数据上送  接收设备周期上报的采集值
//
// 它同时充当"平台侧"的验收脚本：每一步失败都会打印原因并以非 0 退出。
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

// frame 4 字节大端长度 + JSON
func writeFrame(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	hdr := make([]byte, 4)
	binary.BigEndian.PutUint32(hdr, uint32(len(body)))
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

func readFrame(r *bufio.Reader) (map[string]any, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > 1<<20 {
		return nil, fmt.Errorf("帧长异常: %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(buf, &m); err != nil {
		return nil, fmt.Errorf("报文不是 JSON: %v (%s)", err, buf)
	}
	return m, nil
}

type scenario struct {
	conn    net.Conn
	r       *bufio.Reader
	results []result
}

type result struct {
	step string
	ok   bool
	note string
}

func (s *scenario) check(step string, cond bool, note string) {
	s.results = append(s.results, result{step, cond, note})
	status := "PASS"
	if !cond {
		status = "FAIL"
	}
	fmt.Printf("  [%s] %s  %s\n", status, step, note)
}

// waitFor 读到指定 type 的报文，期间收到的其它报文（如周期上报）自动忽略。
func (s *scenario) waitFor(typ string, timeout time.Duration) (map[string]any, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = s.conn.SetReadDeadline(deadline)
		m, err := readFrame(s.r)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return nil, fmt.Errorf("等待 %s 超时", typ)
			}
			return nil, err
		}
		if m["type"] == typ {
			return m, nil
		}
	}
	return nil, fmt.Errorf("等待 %s 超时", typ)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18500", "监听地址")
	wait := flag.Duration("wait", 20*time.Second, "单步等待上限")
	flag.Parse()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Println("监听失败:", err)
		os.Exit(1)
	}
	fmt.Printf("模拟主站已监听 %s\n", *addr)

	conn, err := ln.Accept()
	if err != nil {
		fmt.Println("接受连接失败:", err)
		os.Exit(1)
	}
	defer conn.Close()
	fmt.Printf("设备已连接 %s\n\n", conn.RemoteAddr())

	s := &scenario{conn: conn, r: bufio.NewReader(conn)}
	failed := s.run(*wait)

	fmt.Println()
	if failed > 0 {
		fmt.Printf("结果：%d 步失败\n", failed)
		os.Exit(1)
	}
	fmt.Println("结果：全部通过")
}

func (s *scenario) run(wait time.Duration) int {
	// ---- 1. 握手 ----
	fmt.Println("== 握手 ==")
	if err := writeFrame(s.conn, map[string]any{"type": "hello", "ver": 1}); err != nil {
		fmt.Println("发送 hello 失败:", err)
		return 1
	}
	ack, err := s.waitFor("hello_ack", wait)
	if err != nil {
		s.check("握手应答", false, err.Error())
	} else {
		dev, _ := ack["device"].(string)
		s.check("握手应答", dev != "", fmt.Sprintf("设备编码=%q", dev))
	}

	// ---- 2. 数据上送 ----
	fmt.Println("\n== 数据上送 ==")
	rep, err := s.waitFor("data", wait)
	if err != nil {
		s.check("收到采集上报", false, err.Error())
	} else {
		pts, _ := rep["points"].([]any)
		s.check("收到采集上报", len(pts) > 0, fmt.Sprintf("点位 %d 个", len(pts)))
	}

	// ---- 3. 遥控（等设备把任务跑完再回执）----
	fmt.Println("\n== 遥控 ==")
	orderID := fmt.Sprintf("C-%d", time.Now().UnixNano())
	_ = writeFrame(s.conn, map[string]any{
		"type": "cmd", "id": orderID, "action": "open", "cabinet": 3,
	})
	cmdAck, err := s.waitFor("cmd_ack", wait)
	if err != nil {
		s.check("遥控回执", false, err.Error())
	} else {
		code, _ := cmdAck["code"].(float64)
		sameID := cmdAck["id"] == orderID
		s.check("遥控回执", code == 0 && sameID,
			fmt.Sprintf("id=%v code=%v（回执必须带原指令号）", cmdAck["id"], code))
	}

	// ---- 4. 触发任务 ----
	fmt.Println("\n== 任务编排 ==")
	_ = writeFrame(s.conn, map[string]any{
		"type": "cmd", "id": "T-1", "action": "inspect",
	})
	taskAck, err := s.waitFor("cmd_ack", wait)
	if err != nil {
		s.check("任务回执", false, err.Error())
	} else {
		code, _ := taskAck["code"].(float64)
		s.check("任务回执", code == 0, fmt.Sprintf("code=%v", code))
	}

	failed := 0
	for _, r := range s.results {
		if !r.ok {
			failed++
		}
	}
	return failed
}

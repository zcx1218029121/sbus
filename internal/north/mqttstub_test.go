package north

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"

	"sync"
	"testing"
	"time"
	"trcb/conf"
)

// mqttStub 一个够用就好的 MQTT 3.1.1 服务端桩。
//
// 只实现入站链路需要的那几个包：CONNECT → CONNACK、SUBSCRIBE → SUBACK、
// PINGREQ → PINGRESP，外加主动 PUBLISH。够用来验证
// "订阅主题 → 收到消息 → 交给回调"这条链路，不需要真的 broker。
type mqttStub struct {
	ln   net.Listener
	addr string

	mu       sync.Mutex
	conn     net.Conn
	subs     []string
	subCh    chan []string
	connOnce sync.Once
}

func startMQTTStub(t *testing.T) *mqttStub {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	s := &mqttStub{ln: ln, addr: ln.Addr().String(), subCh: make(chan []string, 4)}
	go s.accept()
	t.Cleanup(func() { _ = ln.Close(); s.closeConn() })
	return s
}

func (s *mqttStub) accept() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conn = c
		s.mu.Unlock()
		go s.serve(c)
	}
}

func (s *mqttStub) serve(c net.Conn) {
	defer c.Close()
	for {
		typ, body, err := readPacket(c)
		if err != nil {
			return
		}
		switch typ {
		case 1: // CONNECT
			_, _ = c.Write(connack(mqttLevel(body)))
		case 8: // SUBSCRIBE
			// 载荷前两字节是 packet id，其余是主题过滤器
			if len(body) < 4 {
				return
			}
			pid := body[0:2]
			filters := parseFilters(body[2:])
			s.mu.Lock()
			s.subs = filters
			s.mu.Unlock()
			select {
			case s.subCh <- filters:
			default:
			}
			ack := []byte{0x90, byte(2 + len(filters))}
			ack = append(ack, pid...)
			for range filters {
				ack = append(ack, 0x01) // 授予 QoS1
			}
			_, _ = c.Write(ack)
		case 12: // PINGREQ
			_, _ = c.Write([]byte{0xD0, 0x00})
		case 14: // DISCONNECT
			return
		}
	}
}

// waitSubscribed 等到客户端订阅成功，返回它订阅的主题。
func (s *mqttStub) waitSubscribed(t *testing.T) []string {
	t.Helper()
	select {
	case f := <-s.subCh:
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("等不到订阅")
		return nil
	}
}

// publish 给已连接的客户端推一条消息（QoS0）。
func (s *mqttStub) publish(topic string, payload []byte) error {
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	if c == nil {
		return fmt.Errorf("没有已连接的客户端")
	}

	body := make([]byte, 0, 2+len(topic)+len(payload))
	body = append(body, byte(len(topic)>>8), byte(len(topic)))
	body = append(body, topic...)
	body = append(body, payload...)

	pkt := []byte{0x30}
	pkt = append(pkt, encodeLength(len(body))...)
	pkt = append(pkt, body...)

	_, err := c.Write(pkt)
	return err
}

func (s *mqttStub) closeConn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		_ = s.conn.Close()
	}
}

// readPacket 读一个 MQTT 包，返回报文类型与载荷（不含固定头与长度字节）。
func readPacket(r io.Reader) (byte, []byte, error) {
	var hdr [1]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	n, err := readLength(r)
	if err != nil {
		return 0, nil, err
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return hdr[0] >> 4, body, nil
}

// mqttLevel 从 CONNECT 载荷里取协议版本（4 = 3.1.1，5 = 5.0）。
func mqttLevel(body []byte) byte {
	if len(body) < 7 {
		return 4
	}
	n := int(binary.BigEndian.Uint16(body[0:2]))
	if len(body) < 2+n+1 {
		return 4
	}
	return body[2+n]
}

// connack 按协议版本回 CONNACK。MQTT5 多一个属性长度字节。
func connack(level byte) []byte {
	if level == 5 {
		return []byte{0x20, 0x03, 0x00, 0x00, 0x00}
	}
	return []byte{0x20, 0x02, 0x00, 0x00}
}

func readLength(r io.Reader) (int, error) {
	var n, mul int
	for i := 0; i < 4; i++ {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		n |= int(b[0]&0x7F) << mul
		if b[0]&0x80 == 0 {
			break
		}
		mul += 7
	}
	return n, nil
}

func encodeLength(n int) []byte {
	var out []byte
	for {
		d := byte(n % 128)
		n /= 128
		if n > 0 {
			d |= 0x80
		}
		out = append(out, d)
		if n == 0 {
			return out
		}
	}
}

func parseFilters(b []byte) []string {
	var out []string
	for len(b) > 0 {
		if len(b) < 2 {
			return out
		}
		l := int(binary.BigEndian.Uint16(b[0:2]))
		if len(b) < 2+l {
			return out
		}
		out = append(out, string(b[2:2+l]))
		b = b[2+l:]
		if len(b) > 0 {
			b = b[1:] // 跳过 QoS 字节
		}
	}
	return out
}

// TestMQTTLinkReceivesMessage 订阅 → 收到消息 → 交给回调。
//
// 这是入站链路里唯一没法用单测覆盖的一段：以前只能靠现场真 broker 验证。
func TestMQTTLinkReceivesMessage(t *testing.T) {
	stub := startMQTTStub(t)

	type got struct {
		topic   string
		payload string
	}
	ch := make(chan got, 4)

	link := NewMQTTLink(confMqtt("tcp://"+stub.addr),
		[]string{"platform/+/cmd"},
		func(topic string, payload []byte) {
			select {
			case ch <- got{topic, string(payload)}:
			default:
			}
		})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := link.Start(ctx); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	defer func() { _ = link.Close(context.Background()) }()

	subs := stub.waitSubscribed(t)
	if len(subs) != 1 || subs[0] != "platform/+/cmd" {
		t.Fatalf("订阅主题 = %v", subs)
	}

	if err := stub.publish("platform/ABC/cmd", []byte(`{"orderNo":"ORD-1"}`)); err != nil {
		t.Fatalf("推送失败: %v", err)
	}

	select {
	case g := <-ch:
		if g.topic != "platform/ABC/cmd" {
			t.Fatalf("topic = %q", g.topic)
		}
		if g.payload != `{"orderNo":"ORD-1"}` {
			t.Fatalf("payload = %q", g.payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("没有收到消息")
	}
}

func confMqtt(broker string) conf.Mqtt {
	return conf.Mqtt{Broker: broker, Client: "stub-test", TimeOut: 5}
}

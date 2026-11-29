package bus

import (
	"sync"
	"time"

	"trcb/internal/domain"

	"github.com/gorilla/websocket"
)

const (
	readTimeout  = 60 * time.Second
	writeTimeout = 10 * time.Second
	sendTimeout  = 2 * time.Second
)

// peerConn 一条已建立的总线连接。
//
// 单写协程：所有发送都串行，保证顺序（同一 workflow 的步骤顺序有意义）。
type peerConn struct {
	ws   *websocket.Conn
	send chan domain.Message
	done chan struct{}
	once sync.Once
}

func newPeerConn(ws *websocket.Conn, queue int) *peerConn {
	c := &peerConn{
		ws:   ws,
		send: make(chan domain.Message, queue),
		done: make(chan struct{}),
	}
	// 写协程必须随连接创建 —— 握手的第一条 hello 也要靠它发出去，
	// 晚启动会与"等应答"互相卡死。
	go c.writeLoop()
	return c
}

func (c *peerConn) close() {
	c.once.Do(func() {
		close(c.done)
		_ = c.ws.Close()
	})
}

func (c *peerConn) writeLoop() {
	for {
		select {
		case <-c.done:
			return
		case m := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.ws.WriteJSON(m); err != nil {
				c.close()
				return
			}
		}
	}
}

// write 入队。返回 false 表示连接已断或队列满。
func (c *peerConn) write(m domain.Message) bool {
	select {
	case c.send <- m:
		return true
	case <-c.done:
		return false
	case <-time.After(sendTimeout):
		return false
	}
}

func (c *peerConn) read() (domain.Message, error) {
	var m domain.Message
	_ = c.ws.SetReadDeadline(time.Now().Add(readTimeout))
	if err := c.ws.ReadJSON(&m); err != nil {
		return m, err
	}
	return m, nil
}

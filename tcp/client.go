package tcp

import (
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
	"trcb"
	"trcb/logger"
)

var log = logger.WithField("🔗", "client")
var _ trcb.Dialer = (*defaultDialer)(nil)
var ErrConnNil = errors.New("connection is nil")

// 连接状态
const (
	StateIdle int32 = iota
	StateConnected
)

var _ trcb.Client = (*Client)(nil)

func NewClientWithProps(id, name string, meta map[string]string, opts ClientOptions) trcb.Client {
	if opts.WriteWait == 0 {
		opts.WriteWait = trcb.DefaultWriteWait
	}
	if opts.ReadWait == 0 {
		opts.ReadWait = trcb.DefaultReadWait
	}

	cli := &Client{
		id:      id,
		name:    name,
		options: opts,
		Meta:    meta,
	}
	return cli
}

type ClientOptions struct {
	Heartbeat time.Duration //登录超时
	ReadWait  time.Duration //读超时
	WriteWait time.Duration //写超时
}
type Client struct {
	sync.Mutex
	//连接的元数据
	Meta trcb.Meta
	id   string
	name string
	// 拨号器 默认拨号器只有一个连接
	trcb.Dialer
	// 连接器
	conn trcb.Conn
	//连接状态
	state   int32
	options ClientOptions
	trcb.Upgrade
}

// GetState implements trcb.Client.
func (c *Client) GetState() int32 {
	return atomic.LoadInt32(&c.state)
}

// 设置连接升级器
func (c *Client) SetUpgrade(up trcb.Upgrade) {
	c.Upgrade = up
}

// 关闭tcp连接
func (c *Client) Close() {
	if c.conn == nil {
		return
	}
	c.conn.Flush()
	c.conn.Close()
	atomic.CompareAndSwapInt32(&c.state, StateConnected, StateIdle)
}

// 连接
func (c *Client) Connect(address string) error {
	if !atomic.CompareAndSwapInt32(&c.state, StateIdle, StateConnected) {
		return fmt.Errorf("client has connected")
	}
	if c.Upgrade == nil {
		return fmt.Errorf("upgrade is nil")
	}
	if c.Dialer == nil {
		c.SetDialer(&defaultDialer{})
	}

	rawConn, err := c.DialAndHandshake(trcb.DialerContext{
		Id:      c.id,
		Name:    c.name,
		Address: address,
		Timeout: trcb.DefaultLoginWait,
	})
	if err != nil {
		atomic.CompareAndSwapInt32(&c.state, StateConnected, StateIdle)
		return err
	}
	// 拨号失败耶
	if rawConn == nil {
		return fmt.Errorf("conn is nil")
	}
	// 升级连接
	c.conn = c.Upgrade(rawConn, c.Meta)
	log.Debugf("✅ %s:%s  连接成功 ", c.ServiceID(), c.ServiceName())
	if c.options.Heartbeat > 0 {
		go func() {
			err := c.heartbealoop()
			if err != nil {
				log.Warn("heartbealoop 💖 stopped  - ", err)
			}
		}()

	}
	return nil
}
func (c *Client) heartbealoop() error {
	tick := time.NewTicker(c.options.Heartbeat)
	for range tick.C {
		// 发送一个ping的心跳包给服务端
		if err := c.ping(); err != nil {
			return err
		}
	}
	return nil
}
func (c *Client) ping() error {
	return c.conn.Flush()
}

// GetMeta implements trcb.Client.
func (c *Client) GetMeta() map[string]string {
	return c.Meta
}

// Read implements trcb.Client.
func (c *Client) Read() (trcb.Frame, error) {
	if c.conn == nil {
		return nil, ErrConnNil
	}
	if c.options.Heartbeat > 0 {
		_ = c.conn.SetReadDeadline(time.Now().Add(c.options.ReadWait))
	} else {
		c.conn.SetReadDeadline(time.Now().Add(trcb.DefaultReadWait))
	}
	f, err := c.conn.ReadFrame()
	if err != nil {
		return nil, err
	}
	return f, nil
}
func (c *Client) ReadRaw(raw []byte) error {
	if c.conn == nil {
		return ErrConnNil
	}
	if c.options.Heartbeat > 0 {
		_ = c.conn.SetReadDeadline(time.Now().Add(c.options.ReadWait))
	}
	_, err := io.ReadFull(c.conn, raw)
	if err != nil {
		return err
	}
	return nil
}

// Send implements trcb.Client.
func (c *Client) Send(frame []byte) error {
	if atomic.LoadInt32(&c.state) != 1 {
		return ErrConnNil
	}
	c.Lock()
	defer c.Unlock()
	err := c.conn.SetWriteDeadline(time.Now().Add(c.options.WriteWait))
	if err != nil {
		return err
	}
	err = c.conn.WriteFrame(frame)
	if err != nil {
		return err
	}
	return c.conn.Flush()
}

// ServiceID implements trcb.Client.
func (c *Client) ServiceID() string {
	return c.id
}

// ServiceName implements trcb.Client.
func (c *Client) ServiceName() string {
	return c.name
}

// SetDialer implements trcb.Client.
func (c *Client) SetDialer(dialer trcb.Dialer) {
	c.Dialer = dialer
}

// Shutdown implements trcb.Client.
func (c *Client) Shutdown() {
	c.Close()
}

type defaultDialer struct {
}

// DialAndHandshake implements trcb.Dialer.
func (d *defaultDialer) DialAndHandshake(ctx trcb.DialerContext) (net.Conn, error) {
	rawConn, err := net.DialTimeout("tcp", ctx.Address, ctx.Timeout)
	if err != nil {
		return nil, err
	}
	return rawConn, err

}

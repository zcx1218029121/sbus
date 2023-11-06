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
	"trcb/rtu"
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

func NewClientWithProps(opts ClientOptions) trcb.Client {
	if opts.WriteWait == 0 {
		opts.WriteWait = trcb.DefaultWriteWait
	}
	if opts.ReadWait == 0 {
		opts.ReadWait = trcb.DefaultReadWait
	}

	cli := &Client{
		options: opts,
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
	// 拨号器 默认拨号器只有一个连接
	trcb.Dialer
	// 连接器
	conn trcb.Conn
	//连接状态
	state   int32
	options ClientOptions
	trcb.Upgrade
}

// GetConn implements trcb.Client.
func (c *Client) GetConn() trcb.Conn {
	return c.conn
}

//发送并读取 读没有加锁 需要调用方自己保证
func (c *Client) SendAndRead(data []byte, Delay int64) (trcb.Frame, error) {
	log.Debugf("send [%x]", data)
	err := c.Send(data)
	if err != nil {
		c.Close()
		return nil, err
	}
	time.Sleep(time.Duration(Delay) * time.Millisecond)
	f, err := c.Read()
	if err != nil {
		c.Close()
		return nil, err
	}
	log.Debugf("read [%x]", f.GetPayload())
	return f, nil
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
func (c *Client) Connect(ctx trcb.DialerContext) error {
	if !atomic.CompareAndSwapInt32(&c.state, StateIdle, StateConnected) {
		return fmt.Errorf("client has connected")
	}
	if c.Upgrade == nil {
		return fmt.Errorf("upgrade is nil")
	}
	if c.Dialer == nil {
		c.SetDialer(&defaultDialer{})
	}

	rawConn, err := c.DialAndHandshake(ctx)
	if err != nil {
		atomic.CompareAndSwapInt32(&c.state, StateConnected, StateIdle)
		return err
	}
	// 拨号失败
	if rawConn == nil {
		return fmt.Errorf("conn is nil")
	}
	// 升级连接
	c.conn = c.Upgrade(rawConn, c.Meta)
	log.Infof("✅  %s  连接成功 ", ctx.Address)
	if c.options.Heartbeat > 0 {
		go func() {
			err := c.heartbealoop()
			if err != nil {
				log.Warn("heartbealoop 💖 stopped  - ", err)
			}
		}()

	}
	// 实验性功能 重连后读取全部数据直到超时
	// _ = c.conn.SetReadDeadline(time.Now().Add(c.options.ReadWait))
	// rubbish, _ := io.ReadAll(c.conn)
	// log.Debugf("读取缓冲数据直到eof %x", rubbish)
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
	rawConn.SetDeadline(time.Now().Add(time.Second * 5))
	rubbish, _ := io.ReadAll(rawConn)
	log.Debugf("清除代理缓冲区 %x", rubbish)

	return rawConn, err
}

// rtu 拨号器
type DefaultRtuDialer struct {
}

// DialAndHandshake implements trcb.Dialer.
func (d *DefaultRtuDialer) DialAndHandshake(ctx trcb.DialerContext) (net.Conn, error) {
	rawConn, err := rtu.DialTimeout(&ctx.Rtu, ctx.Timeout)
	if err != nil {
		return nil, err
	}
	return rawConn, err
}

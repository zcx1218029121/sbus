package link

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
	"trcb"
	"trcb/global"
)

var _ trcb.Server = (*DefaultServer)(nil)

// ServerOptions 连接配置
type ServerOptions struct {
	LoginWait       time.Duration //登录超时
	ReadWait        time.Duration //读超时
	WriteWait       time.Duration //写超时
	options         *ServerOptions
	MessageGPool    int
	ConnectionGPool int
}

type ServerOption func(*ServerOptions)

// DefaultServer 默认连接
type DefaultServer struct {
	Port   string
	listen *net.TCPListener
	trcb.Acceptor
	trcb.MessageListener
	trcb.ConnWrapperMap
	Options *ServerOptions
	quit    int32
	once    sync.Once
}

func (d *DefaultServer) SetAcceptor(acceptor trcb.Acceptor) {
	d.Acceptor = acceptor
}

// SetMessageListener 处理消息的
func (d *DefaultServer) SetMessageListener(listener trcb.MessageListener) {
	d.MessageListener = listener
}

// SetConnWrapperMap 设定连接池
func (d *DefaultServer) SetConnWrapperMap(wrapperMap trcb.ConnWrapperMap) {
	d.ConnWrapperMap = wrapperMap
}

// GetConnWrapperMap 返回所有连接
func (d *DefaultServer) GetConnWrapperMap() trcb.ConnWrapperMap {
	return d.ConnWrapperMap
}

// Start 启动tcp
func (d *DefaultServer) Start() error {
	if d.Acceptor == nil {
		//处理上来的连接用的
		d.Acceptor = new(defaultAcceptor)
	}
	if d.ConnWrapperMap == nil {
		d.ConnWrapperMap = new(connMap)
	}
	serverAddr, err := net.ResolveTCPAddr("tcp", ":"+d.Port)
	if err != nil {
		return err
	}
	d.listen, err = net.ListenTCP("tcp", serverAddr)
	if err != nil {
		return err
	}
	global.GVA_LOG.Sugar().Infof("启动本地tcp主站成功~~~~")
	for {
		//此处堵塞
		accept, err := d.listen.Accept()
		if err != nil {
			global.GVA_LOG.Sugar().Error("处理从站连接失败：" + err.Error())
			continue
		}
		go d.connHandler(accept)
		if atomic.LoadInt32(&d.quit) == 1 {
			break
		}
	}
	return nil
}

func (d *DefaultServer) Push(s string, frame trcb.LogicFrame) error {
	if conn, ok := d.Get(s); ok {
		err := conn.WriteFrame(frame)
		if err != nil {
			return err
		}
	} else {
		return errors.New("session is nil")
	}
	return nil
}

func (d *DefaultServer) PushAndRead(s string, frame trcb.LogicFrame) (trcb.LogicFrame, error) {
	if conn, ok := d.Get(s); ok {
		err := conn.WriteFrame(frame)
		if err != nil {
			return trcb.LogicFrame{}, err
		}
		recvFrame, err := conn.ReadFrame()
		if err != nil {
			return trcb.LogicFrame{}, err
		}
		return recvFrame, nil

	} else {
		return trcb.LogicFrame{}, errors.New("session is nil")
	}
}

func (d *DefaultServer) Shutdown(ctx context.Context) error {
	d.once.Do(func() {
		defer func() {
			if atomic.CompareAndSwapInt32(&d.quit, 0, 1) {
				return
			}
			chanels := d.ConnWrapperMap.All()
			for _, ch := range chanels {
				_ = ch.Close()
				select {
				case <-ctx.Done():
					return
				default:
					continue
				}
			}
		}()

	})
	return nil
}

func (d *DefaultServer) Running() bool {
	return d.quit == 1
}

// 处理上来的连接
func (d *DefaultServer) connHandler(accept net.Conn) {
	id, clientInfo, err := d.Acceptor.Accept(accept, trcb.DefaultLoginWait)
	if err != nil {
		return
	}
	//保存到map之中
	d.Add(id, &clientInfo)
}

// 处理上来的连接
type defaultAcceptor struct {
}

// Accept 将连接保存到内存之中
func (a *defaultAcceptor) Accept(conn net.Conn, timeout time.Duration) (string, trcb.ConnClient, error) {
	id := conn.RemoteAddr().String()
	//获取配置中的数据进行赋值
	client := trcb.ConnClient{}
	return id, client, nil
}

type connMap struct {
	cm sync.Map
}

func (c *connMap) Add(id string, channel trcb.ConnWrapper) {
	c.cm.Store(id, channel)
}

func (c *connMap) Remove(lId string) {
	c.cm.Delete(lId)
}

func (c *connMap) Get(channelId string) (trcb.ConnWrapper, bool) {
	conn, ok := c.cm.Load(channelId)
	if !ok {
		return nil, false
	}
	return conn.(trcb.ConnWrapper), true
}

func (c *connMap) All() []trcb.ConnWrapper {
	var values []trcb.ConnWrapper
	c.cm.Range(func(key, value interface{}) bool {
		values = append(values, value.(trcb.ConnWrapper))
		return true
	})
	return values
}

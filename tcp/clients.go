package tcp

import (
	"sync"
	"trcb"
	"trcb/logger"
)

var _ Clients = (*ClientsImpl)(nil)

var log = logger.WithField("🗺️", "Clients")

// 通道连接管理器
type Clients interface {
	Add(client trcb.Client)
	Remove(id string)
	Get(id string) (client trcb.Client, ok bool)
}
type ClientsImpl struct {
	sync.Map
}

// 添加客户的管理器
func (c *ClientsImpl) Add(client trcb.Client) {
	if client.ServiceID() == "" {
		log.Errorf("client ServiceID cant be nil")
	} else {
		c.Store(client.ServiceID(), client)
	}
}

// Get implements Clients.
func (c *ClientsImpl) Get(id string) (client trcb.Client, ok bool) {
	if id == "" {
		log.Error("ServiceID cant be nil")
		return nil, false
	} else {
		if c, ok := c.Load(id); ok {
			return c.(trcb.Client), ok
		} else {
			return nil, false
		}
	}
}

// Remove implements Clients.
func (c *ClientsImpl) Remove(id string) {
	if id == "" {
		log.Error("ServiceID cant be nil")
	}
	c.Delete(id)
}
func NewClients() Clients {
	return &ClientsImpl{}
}

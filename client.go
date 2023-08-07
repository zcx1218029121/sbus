package trcb

import "net"

var _ ConnWrapper = (*ConnClient)(nil)

// ConnClient 下行设备tcp连接
type ConnClient struct {
	conn net.Conn
	//remoteAddress
	RemoteAddress string
	//规约标识
	Statute string
	//设备类型
	DeviceType string
	//设备型号
	DeviceModel string
	//设备软件版本
	SoftwareVersion string
	//通讯间隔
	CommInterval int
}

func (c *ConnClient) ReadFrame() (LogicFrame, error) {
	//TODO implement me
	panic("implement me")
}

func (c *ConnClient) WriteFrame(frame LogicFrame) error {
	//TODO implement me
	panic("implement me")
}

func (c *ConnClient) WriteAndRead(wf LogicFrame) (LogicFrame, error) {
	//TODO implement me
	panic("implement me")
}

func (c *ConnClient) Flush() error {
	//TODO implement me
	panic("implement me")
}

func (c *ConnClient) ReadLoop(lst MessageListener) error {
	//TODO implement me
	panic("implement me")
}

func (c *ConnClient) Close() error {
	return c.conn.Close()
}

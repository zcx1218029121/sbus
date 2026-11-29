package router

type RouterGroup struct {
	ReadRouter
	WriteRouter
	SysRouter
	ConfigRouter
	BusRouter
}

var RouterGroupApp = new(RouterGroup)

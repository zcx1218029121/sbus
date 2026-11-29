package router

type RouterGroup struct {
	ReadRouter
	WriteRouter
	SysRouter
	ConfigRouter
}

var RouterGroupApp = new(RouterGroup)

package router

type RouterGroup struct {
	ReadRouter
	WriteRouter
	SysRouter
}

var RouterGroupApp = new(RouterGroup)

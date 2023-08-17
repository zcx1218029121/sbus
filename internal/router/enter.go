package router

type RouterGroup struct {
	ReadRouter
	WriteRouter
}

var RouterGroupApp = new(RouterGroup)

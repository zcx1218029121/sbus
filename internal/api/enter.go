package api

type ApiGroup struct {
	WriteApi
	ReadApi
	SysApi
	InitDefaultApi
}

var ApiGroupApp = new(ApiGroup)

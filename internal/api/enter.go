package api

type ApiGroup struct {
	WriteApi
	ReadApi
	SysApi
	InitDefaultApi
	ConfigApi
	LiveApi
	BusApi
}

var ApiGroupApp = new(ApiGroup)

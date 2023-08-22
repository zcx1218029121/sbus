package api

type ApiGroup struct {
	WriteApi
	ReadApi
	SysApi
}

var ApiGroupApp = new(ApiGroup)

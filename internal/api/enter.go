package api

type ApiGroup struct {
	WriteApi
	ReadApi
	SysApi
	InitDefaultApi
	ConfigApi
	LiveApi
	BusApi
	BranchApi
	NorthApi
}

var ApiGroupApp = new(ApiGroup)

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
	JobApi
	AuthApi
}

var ApiGroupApp = new(ApiGroup)

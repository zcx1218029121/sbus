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
	BusConfigApi
	NorthConfigApi
	NorthTopicApi
	ReportApi
}

var ApiGroupApp = new(ApiGroup)

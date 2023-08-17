package api

type ApiGroup struct {
	WriteApi
	ReadApi
}

var ApiGroupApp = new(ApiGroup)

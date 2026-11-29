package router

import (
	"trcb/internal/api"

	"github.com/gin-gonic/gin"
)

type ReadRouter struct{}

func (s *ReadRouter) Init(group *gin.RouterGroup) {
	read := group.Group("/read")
	read.GET("/one", api.ApiGroupApp.ReadApi.ReadOne)
	read.GET("/all", api.ApiGroupApp.ReadApi.ReadAll)
	read.POST("/manual", api.ApiGroupApp.ReadApi.Manual)
	//换电柜接口
	read.GET("/getAll", api.ApiGroupApp.ReadApi.GetAll)
	//获取换电柜编号信息
	read.GET("/getNumber", api.ApiGroupApp.ReadApi.GetTheNumber)
	//登录
	read.POST("/login", api.ApiGroupApp.ReadApi.LogIn)
	//换电柜检测
	read.GET("/cabinetDetection", api.ApiGroupApp.ReadApi.CabinetDetection)
	//仓室检测
	read.GET("/warehouseInspection", api.ApiGroupApp.ReadApi.WarehouseInspection)
	//VTG检测
	read.GET("/vTGDetection", api.ApiGroupApp.ReadApi.VTGDetection)
	//开启VTG
	read.POST("/startVTG", api.ApiGroupApp.ReadApi.StartVTG)
}

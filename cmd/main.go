package main

import (
	"encoding/binary"
	"net"

	"trcb"
	"trcb/core"
	"trcb/global"
	"trcb/logger"
	_ "trcb/mb"
	"trcb/request"
	"trcb/response"
	"trcb/tcp"
	"trcb/tcp/decoder"

	"github.com/gin-gonic/gin"
)

func main() {
	_ = logger.Init(logger.Settings{
		Level:    "trace",
		Filename: "./data/gateway.log",
	})
	cli := tcp.NewClientWithProps(tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	global.GVA_VP = core.Viper()
	global.GVA_STORE = trcb.NewStatsStorage()
	global.GVA_DMS = trcb.NewDeviceModels()
	global.GVA_DS = core.BuildDevices(global.GVA_CONFIG.Devices)
	global.GVA_DMS = core.BuildDeviceModels(global.GVA_CONFIG.Model, global.GVA_STORE, global.GVA_DS)
	r := gin.Default()

	api := r.Group("/api")
	{
		read := api.Group("/read")
		{
			read.GET("/one", func(ctx *gin.Context) {
				id := ctx.Query("id")
				if vo, ok := global.GVA_STORE.Get(id); ok {
					response.OkWithData(vo, ctx)
				} else {
					response.FailWithMessage("not find'", ctx)
				}
			})
			read.GET("/all", func(ctx *gin.Context) {
				response.OkWithData(global.GVA_STORE.All(), ctx)
			})
		}
		// 写入点位
		api.POST("/write", func(ctx *gin.Context) {
			wreq := &request.WriteReq{}
			ctx.BindJSON(&wreq)
			if dm, ok := global.GVA_DMS.Get(wreq.ID); !ok {
				response.FailWithMessage("not find ", ctx)
			} else {
				resp, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: wreq.Points})
				if err != nil {
					response.FailWithMessage(err.Error(), ctx)
					return
				} else {
					response.OkWithData(resp, ctx)
				}
			}
		})
		api.GET("/status", func(ctx *gin.Context) {
			result := make([]response.DevResp, 0)
			for _, dm := range global.GVA_DMS.All() {
				result = append(result, response.DevResp{ID: dm.ServiceID(), Name: dm.ServiceName(), State: dm.GetState()})
			}
			response.OkWithData(result, ctx)
		})
	}
	r.Run(":9999")

}

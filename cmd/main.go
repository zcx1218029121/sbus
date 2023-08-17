package main

import (
	"encoding/binary"
	"net"

	"trcb"
	"trcb/global"
	"trcb/logger"
	"trcb/mb"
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
	cli := tcp.NewClientWithProps("1", "", trcb.Meta{}, tcp.ClientOptions{})
	cli.SetUpgrade(func(rawConn net.Conn, meta trcb.Meta) trcb.Conn {
		return decoder.NewLengthFieldBasedConn(rawConn, 2, 65535, 1, 2, 0, binary.BigEndian)
	})
	global.GVA_STORE = trcb.NewStatsStorage()
	global.GVA_DMS = trcb.NewDeviceModels()
	dev := mb.NewDeviceWithAddress("down.zanp.cn:5004")
	dm := trcb.NewDeviceModel(dev, trcb.Model{ID: "1", Name: "信号源1", Points: []trcb.Point{
		{Address: "1!400001", ID: "1", Name: "Ua", Rate: 0.01, Symbol: "V"},
		{Address: "1!400002", ID: "2", Name: "Ub", Rate: 0.01, Symbol: "V"},
		{Address: "1!400003", ID: "3", Name: "Uc", Rate: 0.01, Symbol: "V"},
		{Address: "1!400004", ID: "4", Name: "Ia", Rate: 0.01, Symbol: "A"},
		{Address: "1!400005", ID: "5", Name: "Ib", Rate: 0.01, Symbol: "A"},
		{Address: "1!400006", ID: "6", Name: "Ic", Rate: 0.01, Symbol: "A"},
		{Address: "1!400007", ID: "7", Name: "Fuab", Rate: 0.1, Symbol: "度"},
		{Address: "1!400008", ID: "8", Name: "Fuac", Rate: 0.1, Symbol: "度"},
		{Address: "1!400009", ID: "9", Name: "Fuia", Rate: 0.1, Symbol: "度"},
		{Address: "1!400010", ID: "10", Name: "Fuib", Rate: 0.1, Symbol: "度"},
		{Address: "1!400011", ID: "11", Name: "Fuic", Rate: 0.1, Symbol: "度"},
		{Address: "1!400012", ID: "12", Name: "Uas", Rate: 0.01, Symbol: "V"},
		{Address: "1!400013", ID: "13", Name: "Ubs", Rate: 0.01, Symbol: "V"},
		{Address: "1!400014", ID: "14", Name: "Ucs", Rate: 0.01, Symbol: "V"},
		{Address: "1!400015", ID: "15", Name: "Ias", Rate: 0.01, Symbol: "A"},
		{Address: "1!400016", ID: "16", Name: "Ibs", Rate: 0.01, Symbol: "A"},
		{Address: "1!400017", ID: "17", Name: "Ics", Rate: 0.01, Symbol: "A"},
		{Address: "1!400018", ID: "18", Name: "Fuabs", Rate: 0.1, Symbol: "度"},
		{Address: "1!400019", ID: "19", Name: "Fuacs", Rate: 0.1, Symbol: "度"},
		{Address: "1!400020", ID: "20", Name: "Fuias", Rate: 0.1, Symbol: "度"},
		{Address: "1!400021", ID: "21", Name: "Fuibs", Rate: 0.1, Symbol: "度"},
	}}, global.GVA_STORE)

	dm2 := trcb.NewDeviceModel(dev, trcb.Model{ID: "2", Name: "信号源2", Points: []trcb.Point{
		{Address: "2!401006", ID: "1", Name: "I1", Rate: 0.001, Symbol: "A"},
		{Address: "2!401007", ID: "2", Name: "I2", Rate: 0.001, Symbol: "A"},
		{Address: "2!401008", ID: "3", Name: "I3", Rate: 0.001, Symbol: "A"},
		{Address: "2!401009", ID: "4", Name: "I4", Rate: 0.001, Symbol: "A"},
		{Address: "2!401010", ID: "5", Name: "I5", Rate: 0.001, Symbol: "A"},
		{Address: "2!401011", ID: "6", Name: "I6", Rate: 0.001, Symbol: "A"},
		{Address: "2!401012", ID: "7", Name: "Fuab", Rate: 0.001, Symbol: "A"},
		{Address: "2!401013", ID: "8", Name: "Fuac", Rate: 0.001, Symbol: "A"},
		{Address: "2!401014", ID: "9", Name: "Fui1", Rate: 0.001, Symbol: "A"},
		{Address: "2!401015", ID: "10", Name: "Fui2", Rate: 0.001, Symbol: "A"},
		{Address: "2!401016", ID: "11", Name: "Fui3", Rate: 0.001, Symbol: "A"},
		{Address: "2!401017", ID: "12", Name: "Fui4", Rate: 0.001, Symbol: "A"},
		{Address: "2!401018", ID: "13", Name: "Fui5", Rate: 0.001, Symbol: "A"},
		{Address: "2!401019", ID: "14", Name: "Fui6", Rate: 0.001, Symbol: "A"},
	}}, global.GVA_STORE)
	global.GVA_DMS.Add(dm)
	global.GVA_DMS.Add(dm2)
	go dm.ReadLoop()
	go dm2.ReadLoop()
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

			api.GET("/send", func(ctx *gin.Context) {
				lf, err := dm.Write(&trcb.LogicFrame{Cmd: trcb.Write, Points: []trcb.Point{{ID: "12", Value: 20.99}, {ID: "13", Value: 13.99}}})
				if err != nil {
					response.FailWithMessage(err.Error(), ctx)
				} else {
					response.OkWithData(lf, ctx)
				}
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

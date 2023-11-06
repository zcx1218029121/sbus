package main

import (
	"encoding/json"
	"trcb/model"

	"github.com/gin-gonic/gin"
)
// 模拟服务器
func main() {
	r := gin.Default()
	r.POST("/api/callback", func(ctx *gin.Context) {
		var resp *model.MainBranch
		ctx.BindJSON(&resp)
		payload, err := json.Marshal(resp)
		if err != nil {
			println(err)
		}
		println(string(payload))

	})
	r.Run(":9997")
}

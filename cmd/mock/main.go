package main

import (
	"fmt"
	"math"
)

// 模拟服务器
func main() {

	num := 17.2002365
	result := math.Round(num*100) / 100
	fmt.Printf("原始数字: %v, 保留两位小数后: %v\n", num, result)

	// r := gin.Default()
	// r.POST("/api/callback", func(ctx *gin.Context) {
	// 	var resp *model.MainBranch
	// 	ctx.BindJSON(&resp)
	// 	payload, err := json.Marshal(resp)
	// 	if err != nil {
	// 		println(err)
	// 	}
	// 	println(string(payload))

	// })
	// r.Run(":9997")
}

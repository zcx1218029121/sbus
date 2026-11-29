package router

import (
	"net"

	"github.com/gin-gonic/gin"
)

// localOnly 只允许来自本机回环地址的请求。
//
// /api/fun 会执行调用方给定的 Lua，等价于任意代码执行；
// 跨机调度请走总线（/api/bus/ws，带共享密钥），不要暴露这个口子。
func localOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 用真实 TCP 对端，不用 ClientIP()——后者会信任 X-Forwarded-For，可被伪造
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			host = c.Request.RemoteAddr
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			c.AbortWithStatusJSON(403, gin.H{
				"code": 403,
				"msg":  "/api/fun 仅允许本机调用；跨机调度请使用总线",
			})
			return
		}
		c.Next()
	}
}

# Project Title
modbus 驱动
## Table of Contents

- [Project Title](#project-title)
  - [Table of Contents](#table-of-contents)
  - [About ](#about-)
  - [Getting Started ](#getting-started-)

## About <a name = "about"></a>

支持 modbus-Rtu modbus-tcp modbus-ascii
同时支持 tcp 透传 modbus-Rtu
串口透传 modbus-tcp
tcp 透传 modbus-ascii


## Getting Started <a name = "getting_started"></a>
```go
buildr:=trcb.GetBuilder("modbus")
buildr(("设备id", trcb.DialerContext{
				Address: "ip地址",
				Rtu:     conf, // rtu配置
				Delay:   int64(delay), // 读取延迟
			}))
```
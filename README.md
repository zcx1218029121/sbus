# SBUS 南向设备总线

## Table of Contents

- [SBUS 南向设备总线](#sbus-南向设备总线)
  - [Table of Contents](#table-of-contents)
  - [About ](#about-)
  - [Getting Started ](#getting-started-)
    - [Prerequisites](#prerequisites)
    - [Installing](#installing)

## About <a name = "about"></a>

支持modbusrtu modbustcp modbusascill ect-645-2007 的南向设备总线

支持lua脚本下发线性流程控制
支持lua脚本的基本控制

## Getting Started <a name = "getting_started"></a>

windows 环境下构建 liunx arm 的文件
```shell
./build.ps1 linux arm
```
 liunx 环境下构建 liunx arm 的文件
```shell
bali -a arm -t liunx -z
```
### Prerequisites
安装bali 打包工具
```
go install github.com/balibuild/bali/v2/cmd/
```

### Installing

建议使用 modd 进行部署 modd 的配置文件会一起打包到压缩包中,请自行选择modd版本 

https://github.com/cortesi/modd


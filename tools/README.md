# 开发辅助工具

## mbsim —— 虚拟串口 Modbus RTU 从站

没有硬件时用来冒烟测试"配置 → 通道 → 串口 → 协议 → 采集"整条链路。

它在 macOS/Linux 上创建伪终端（PTY），在该路径上扮演 Modbus 从站：
功能码 `0x03` / `0x04` 读寄存器、`0x06` 写单个寄存器。
寄存器初值固定为 `1000+i`，便于断言。

### 用法

```bash
# 1. 编译
go build -o /tmp/mbsim ./tools/mbsim

# 2. 起虚拟串口（会打印 /dev/ttysNNN，并写入 pty.txt）
/tmp/mbsim -pathfile /tmp/pty.txt -slave 1 &

# 3. 准备冒烟目录
mkdir -p /tmp/smoke/sqldb && cp -R lua /tmp/smoke/lua
PTY=$(cat /tmp/pty.txt)

# 4. 写 config.toml（关键项）
#    [Devices] "1" = { p="modbus", rtu={ name="<PTY>" } }
#    [Model]   点位 1!400001 / 1!400002，再加一个 Ca 计算点
#    [BranchMannager] Type = 1   # HTTP 模式，避免连接 MQTT broker
#    [Mqtt] Interval = 0         # 关闭变动上送
#    Full = { model = [], Interval = 1 }
#    模型 interval = 500         # 采集周期

# 5. 跑起来
go build -o /tmp/smoke/sbus ./cmd
cd /tmp/smoke && ./sbus &

# 6. 断言：p1=1000, p2=1001, sum(计算点)=2001
curl -s http://127.0.0.1:18099/api/v1/live
```

`lua/` 目录必须放在二进制旁边（或通过 config.toml 的 `Lua` 指定绝对路径），
因为计算点求值需要 `resp.lua`。

### 已知限制

- 每个 `Read` 当作一个完整 RTU 帧处理，不做流式拆包
- 只支持 0x03/0x04/0x06

> 注意：mbsim 只在 macOS 上构建。它用到的 PTY ioctl（`TIOCPTYGRANT` 等）
> 是 Darwin 专有的，Linux 上 `go build ./...` 会自动跳过这个工具。

## IEC 60870-5-104（电网调度）

两个联调工具，基于 `github.com/thinkgos/go-iecp5`：

### iec104rtu —— 装置侧（从站）

把 sbus 的采集点位映射成 104 的遥测，供电网主站召唤：

```bash
go run ./tools/iec104rtu -listen :2404 -sbus http://127.0.0.1:9999 -job 1
```

启动时会打印点位与信息对象地址（IOA）的映射表。
- 收到**总召唤**：把当前值整包上送（原因 20）
- 每 `-change` 秒把**有变化的点**自发上送（原因 3）
- 收到**单命令/双命令**（遥控）：回调 sbus 触发任务 `-job` 指定的任务

### iec104master —— 主站侧（客户端）

```bash
go run ./tools/iec104master -addr 127.0.0.1:2404 -cmd-ioa 16387
```

连上后发总召唤，打印收到的遥测；带 `-cmd-ioa` 时再下发一条单命令。

### 实测

```
从站  点位映射：16385 battery.current … 16390 meter.u
主站  收到遥测 6 个（原因=20 总召唤），自发 6 个（原因=3）
主站  下发单命令 IOA=16387
从站  遥控 IOA=16387 → 触发任务 1 → job-巡检-... 执行完成
```

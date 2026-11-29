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

# SBUS 设备总线

边缘侧设备总线：**南向协议接入 + Lua 编排 + 北向上报 + 局域网多机协同**。

面向充换电柜、储能、微网一类的现场设备：把不同协议的设备统一成点位模型，
用可配置的任务编排表达业务动作，再按现场情况选择直连平台或由一台调度器
统管多台执行器。

---

## 特性

### 南向接入

- **Modbus** RTU / TCP / ASCII，**DL/T 645**
- 地址、字节序、功能码由协议自己声明，前端按协议渲染结构化表单
- 点位类型覆盖标量（Uint16/Int32/Float32…）、字符串、十六进制、数组
- **计算点**：用 Lua 表达式从其它点位派生
- **失败保值**：通信中断时保留最后已知值并标记离线，不会把看板清零
- 慢点位自动退避，避免个别点拖慢整轮采集

### 配置

- 物模型、通道、协同、北向配置**以数据库为权威源**，页面改完即时生效
- 点位地址由协议驱动声明（新增协议不需要改前端）
- 元数据按键由协议自己声明，未声明的原样透传
- 保存前强校验：只拒绝"必然跑不起来"的配置，不假设协议语义

### 编排

- 任务定义与"一次执行"分离，执行记录可回查
- 触发方式：手动 / 固定间隔 / cron
- 步骤两种写法：
  - **低手模式**：选动作填表单（读点位、写点位、等待到达、条件判断、循环…），
    由后端生成 Lua
  - **高手模式**：直接写 Lua，保持 `resp.lua` 契约（`resp.ok / fail / abort / go`）
- 步骤可指定执行位置：`local` / `node:<节点>` / `model:<模型>`
- **脚本可直接触发任务**：接缝脚本与步骤脚本都能
  `runJob("夜间巡检", { cabinet = 3 })`，入参是对象（与任务默认参数合并）。
  于是协议帧 → 一次可编排的控制，控制逻辑不写死在协议适配里
- **请求/应答型入站可等结果**：接缝脚本另有 `runJobWait(name, params, 超时ms, 回调?)`，
  等执行完再继续，用于"平台下发一帧、要拿到执行结果才能回帧"。
  它阻塞的是 app 层的入站 worker，不占用引擎执行槽（步骤脚本里没有这个入口，
  否则引擎并发为 1 时会自锁）
- **接缝可直接发送**：`send("grid/reply", { device = "HS01" })`，
  握手/心跳这类要在接缝当场回的协议不用经过编排；字符串报文按原样发，
  不套 JSON
- **连接级会话**：接缝脚本可用 `session` 对象保存跨帧状态
  （`session.stage = "ready"`），并读取 `session.id` / `session.remote` / `session.since`；
  重连即换新会话，不留上一轮的鉴权状态
- **协议可声明帧类型**：解析协议能列出自己支持的 frame（如 hello / data），
  页面直接把帧类型列出来，入站规则写 `通道/帧类型` 即可分帧处理
- 失败按指数退避重试，超限后标记异常结束

### 北向

- 传输：**MQTT** / **HTTP 回调** / **裸 TCP**，可页面切换
- **多通道并行**：可同时上报多个平台（本地 + 云端 + 第三方），
  每个通道自己的传输、地址、主题；入站规则按通道归属，
  回帧自动回到来源通道
- 裸 TCP 只负责连接，**分帧与解析协议可注册**（line / len4 / 自定义，
  电网等私有协议各写一个 codec，链路与上层都不用改）
- 异步有界队列：不阻塞采集与编排；队列满丢弃最旧并计数
- 断线期间数据留在队列，恢复后按序补发；发送幂等去重
- 定时上报 + 变化上报

### 局域网协同

- `master` 调度 / `slave` 执行 / `standalone` 单机，同一份二进制
- **连接方向反转**：从机主动出站连调度器（WebSocket，复用 HTTP 端口），
  从机不监听任何端口 —— 不受 NAT、防火墙、地址漂移影响
- 调度器按步骤的目标派发，从机执行后回结果（保持 abort / go 语义）
- 从机只做南向：采集数据经总线汇总到调度器，由其统一北向上报
- 握手使用共享密钥，未配置密钥时总线拒绝启动

### 控制台

Vue 3 + Element Plus，`go:embed` 内嵌，同源托管（无需单独部署前端）。

| 页面 | 内容 |
|---|---|
| 物模型 | 模型与点位增删改、按协议的结构化地址编辑 |
| 实时值 | 当前值看板、离线提示、按点位过滤 |
| 通道 | 串口/TCP 参数，改完即时重建设备 |
| 任务 | 任务定义、低手/高手步骤编辑、执行记录 |
| 协同 | 成员表、编排任务、总线配置 |
| 北向 | 连接状态与投递计数、传输与地址配置 |

---

## 界面

> 截图取自两台节点的演示环境：调度器（M1）+ 执行器（S1），各挂一台虚拟串口从机。

| 实时值 | 任务 |
|---|---|
| ![实时值](docs/screenshots/03-live.png) | ![任务](docs/screenshots/05-jobs.png) |

| 局域网协同 | 北向连接 |
|---|---|
| ![协同](docs/screenshots/06-bus.png) | ![北向](docs/screenshots/07-north.png) |

| 物模型 | 通道 | 登录 |
|---|---|---|
| ![物模型](docs/screenshots/02-models.png) | ![通道](docs/screenshots/04-channels.png) | ![登录](docs/screenshots/01-login.png) |

## 架构

```
                 ┌────────────────── 控制台 (Vue, 内嵌) ──────────────────┐
                 │                                                      │
   平台/电网协议   │                                                      │
        │        ▼                                                      ▼
        │  ┌───────────────────────────────────────────────────────────────┐
        │  │                      initialize（只做接线）                    │
        │  └───────────────────────────────────────────────────────────────┘
        │        │                                                      │
        ▼        ▼                                                      ▼
 ┌──────────────┐   ┌──────────────────┐   ┌──────────────┐   ┌──────────────┐
 │ app/ingress  │   │  app/workflow    │   │ app/uplink   │   │  adapter     │
 │ 平台报文     │──▶│  编排运行时       │──▶│ 上行数据面    │◀──│  mb / p645   │
 │  → 标准任务  │   │  + app/jobs      │   │ 触发/组装/路由│   │  采集与写点   │
 └──────────────┘   └──────────────────┘   └──────────────┘   └──────────────┘
        │                    │                     │                  │
        └──────────┬─────────┴─────────┬───────────┘                  │
                   ▼                   ▼                              ▼
            ┌────────────┐      ┌────────────┐              ┌──────────────┐
            │  seam      │      │   north    │              │  状态存储     │
            │ JSON ↔ Lua │      │ MQTT/HTTP  │              │  内存快照     │
            └────────────┘      │ 队列/重试  │              └──────────────┘
                                └────────────┘
                                      │
                                      ▼
                                ┌────────────┐
                                │    bus     │
                                │ hub/agent  │
                                └────────────┘
```

### 两条报文路径

把"数据怎么出去"和"命令怎么进来"分开看，结构就清楚了。

**上行（数据出）**

```
采集驱动 ──点位 JSON──▶ 状态存储 ──▶ uplink.assemble ──▶ uplink.OutRules ──▶ north ──▶ 平台
                                        │                    │
                                    标准报文（平台无关）   平台报文（可拆条/改主题）
```

- `assemble`：定时全量 / 变化触发，内置格式或一段 Lua 从**原始采集值**组装
- `OutRules`：把标准报文改写成平台要的形状，可一条拆多条、可改主题
- `north`：只管发——MQTT 还是 HTTP、队列、重试、幂等都在这里

**入站（命令进）**

```
平台 ──▶ north 链路 ──▶ ingress.Accept ──▶ workflow ──▶ 设备动作
                             │                 │
                        平台报文 → 标准任务   local / node:S1 / model:xxx
```

- `ingress`：主题 + Lua 决定怎么理解这份报文，转成标准任务
- `workflow`：按步骤执行，可落到本机、指定节点或持有某模型的节点

### 关键端口

层与层之间只通过这些接口耦合，换实现不动调用方：

| 端口 | 声明在 | 实现 | 作用 |
|---|---|---|---|
| `Sink` | `app/uplink` | `initialize`（包 north 通道） | 一条上报通道 |
| `Router` | `app/uplink` | `SingleRouter`（按复数设计） | 决定发给哪些通道 |
| `Transformer` | `north` | `uplink.OutRules` | 发出去之前怎么改报文 |
| `Ingress` | `app/ingress` | 自身 | 平台报文 → 标准任务 |
| `StepExecutor` | `app/workflow` | `bus.Router` / 本地执行器 | 步骤落到哪 |
| `CommandChannel` | `app/workflow` | `north.Switchable` | 命令从哪来 |

### 为什么这么切

通道会变，数据不变；协议会变，语义不变。

- 今天用 HTTP 回调，明天换 MQTT，后天两条并行——**只动 `north` 和配置**，
  触发与组装不受影响
- 平台报文格式再怪，最后都要变成 JSON——**差异全部收敛到 `seam`**，
  用一段 Lua 接住，上报与控制都不必为它重新开发；
  脚本里 `runJob` 把一次协议帧变成一段可编排的控制
- 从机模型不进本机配置库，但实时库里有——所以"可选模型"统一由
  `mergedModels` 给出并标注 `source`，新界面不会重复踩坑

### 设计取向

- **domain 零依赖**，app 只依赖端口，adapter 向外接世界
- **编排只做编排**：不碰采集细节，步骤通过统一执行器落到本地或远端
- **上报只做上报**：不关心底层是 MQTT 还是 HTTP
- **接入口只做翻译**：不关心字节是从哪条链路来的
- **传输只做传输**：`north` 里没有一行 Lua，也不 import 任何 app 包
- **控制序列是数据**：协议帧只负责触发（`runJob`），怎么走留在任务定义里
- **消息只有一种**：北向与总线共用 `domain.Message`（逻辑协议），
  编码方式由传输层决定

---

## 快速开始

### 环境

- Go 1.18+
- 前端已内嵌（`web/dist` 随仓库提交），**不需要 Node 也能直接构建**

### 构建与运行

```bash
cp config.example.toml config.toml   # 按现场情况修改
go build -o sbus ./cmd
./sbus
```

`config.toml` 不在仓库里（含凭据），只有示例 `config.example.toml`。

首次启动会创建 `sqldb/` 下的数据库，并把 `config.toml` 里的
`[Devices]` / `[Model]` / `[Bus]` / `[Mqtt]` 播种进库；之后以库为准，
页面上的修改会覆盖文件里的初值（想重新播种就删掉 `sqldb/`）。

打开 `http://<设备IP>:9999` 进入控制台。

### Docker

```bash
docker build -t sbus:latest .
docker run -d --name sbus -p 9999:9999 -v ./sqldb:/app/sqldb sbus:latest
```

交叉编译可用 `--build-arg TARGETOS=linux --build-arg TARGETARCH=arm64`。

---

## 配置

### 进程级（`config.toml`，需要重启）

> 仓库只提供 `config.example.toml`，复制为 `config.toml` 后使用。

| 段 | 说明 |
|---|---|
| `[local]` | 监听端口、柜编号、日志级别 |
| `[Auth]` | 控制台登录用户名/密码；两者都留空则不启用认证 |

### 运行期（页面可改，改完即时生效）

| 项 | 位置 |
|---|---|
| 物模型与点位 | 物模型页 |
| 通道（串口/TCP） | 通道页 |
| 协同（角色、节点、密钥） | 协同页 → 配置 |
| 北向（MQTT / HTTP） | 北向页 → 配置 |
| 任务与定时 | 任务页 |

> `config.toml` 只在其对应表为空时用于首次播种，之后不再覆盖数据库。

---

## 主要接口

```
# 认证
POST   /api/v1/login            登录（会话 cookie）
GET    /api/v1/me               当前会话
POST   /api/v1/logout

# 物模型与通道
GET    /api/v1/models           列表
PUT    /api/v1/models/:id       保存（含点位）
GET    /api/v1/channels         通道列表
PUT    /api/v1/channels/:id     改通道（即时重建该通道上的采集任务）

# 运行期
GET    /api/v1/live             当前值快照
GET    /api/v1/north            北向队列与投递计数
GET    /api/v1/north/config     北向配置
GET    /api/v1/bus/peers        协同成员表
GET    /api/v1/bus/config       协同配置

# 任务编排
GET    /api/v1/jobs             任务定义
POST   /api/v1/jobs/:id/run     立即执行
GET    /api/v1/branch?job=<名>  执行记录
POST   /api/v1/branch           临时下发一次性任务
```

---

## 目录结构

```
cmd/                入口（main）
conf/               配置结构（toml）
core/               路由装配、设备与模型构建
initialize/         启动装配：日志、数据库、采集、编排、北向、总线
internal/
  domain/           纯模型（Reading / Message / Operation …）
  app/
    uplink/         上行数据面：触发、组装、出站规则、选通道
    ingress/        控制接入：平台报文 → 标准任务
    workflow/       编排引擎：调度、重试退避、跳转、崩溃隔离
    jobs/           任务定义、cron、动作模板、步骤编译
    configsvc/      配置写入：校验 → 落库 → 只重建受影响的部分
    configcheck/    保存前的配置校验
  seam/             接缝：标准 JSON ↔ 平台报文的 Lua 转换
                    以及拆包器（Framer）与解析协议（Codec）注册表
  north/            北向连接层：Gateway（队列/重试/幂等）+ Link（MQTT/HTTP）
  bus/              局域网总线：hub（master）/ agent（slave）/ 步骤路由
  adapter/          持久化与接口适配
  vm/               Lua 运行时（宿主能力收敛）
mb/                 Modbus 驱动
p645/               DL/T 645 驱动
lua/                脚本运行时依赖（resp / json / socket）
web/                前端源码与内嵌产物
tools/mbsim/        虚拟串口 Modbus 从机，用于无硬件调试
```

---

## 开发

```bash
# 后端测试
go test ./...
go vet ./...

# 前端（改动后必须重新构建并重新编译二进制，因为 dist 是内嵌的）
cd web && npm install && npm run build && cd ..
go build -o sbus ./cmd
```

无硬件时可用 `tools/mbsim` 起一个虚拟串口从机，详见 `tools/README.md`。

---

## 安全

| 入口 | 保护 |
|---|---|
| `/api/v1/*` | 登录会话（`[Auth]` 配置后生效） |
| `/api/bus/ws` | 总线共享密钥（未配置密钥时总线拒绝启动） |
| `/api/fun` | 仅允许本机回环访问 |

建议：

- 现场部署务必配置 `[Auth]` 与 `Bus.Secret`
- 控制台不要直接暴露到公网，经反向代理或 VPN 访问
- `config.toml` 内的密码为明文，请限制文件权限（`chmod 600 config.toml`）

---

## 许可

[MIT License](LICENSE) —— 可自由使用、修改、分发与商用，只需保留版权与许可声明。

欢迎提 Issue 与 Pull Request。提交前请确保 `go build ./...`、`go vet ./...`
与 `go test ./...` 均通过。

# domain / port / app 骨架

这一组包是架构改造的**第一块接缝**：把"配置、取值、操作"从原来的
`trcb.Point` / `trcb.Model` / `trcb.LogicFrame` 里拆出来，并证明
**轮询型驱动与会话型协议可以归一化到同一个产出面**。

## 依赖方向（单向，不可回指）

```
adapter ──► app ──► port ──► domain
   │         │        │         │
   └─────────┴────────┴─────────┘  只能向内
```

- `internal/domain`：**零外部依赖**，只用标准库。不认识串口、MQTT、gin、SQL。
- `internal/port`：只依赖 `domain`。定义接口，不含实现。
- `internal/app`：只依赖 `domain` + `port`。编排管道，不含业务规则。
- `internal/fake`：测试替身，只依赖 `domain` + `port`。

## 两个核心约定

### 1. 两种驱动形态，一个产出面

| | 轮询型 `port.Poller` | 会话型 `port.Protocol` |
|---|---|---|
| 适用 | modbus、645 | 698.45、1376.1 |
| 交互 | 一次一批标量读/写 | 建会话 → 发服务 → 收上报 |
| 值 | `Reading.Scalar` | `Reading.Payload`（opaque JSON） |
| 适配器 | `app.PollingSource` | `app.SessionSource` |

两者都实现 `port.ReadingSource`，下游 `Pipeline` / `Store` /
`ChangeDetector` / `Reporter` **完全不区分**。

### 2. 六个字段稳定，其余透传

```go
Reading{ ItemID, ModelID, At, Quality, Code, Scalar?, Payload? }
Operation{ ModelID, ItemID, Service, Scalar?, Args?, Timeout }
```

- `Scalar` 是标量快路径，`Payload` 为 nil 时零额外开销
- `Args` / `Payload` 是 opaque JSON，**schema 由协议包定义**
- 语义校验下沉到 `Protocol.Validate`（它才懂 OAD / AFN）
- 通用治理（幂等、权限、超时、并发、审计）留在 app 层

## 已验证的行为

`go test ./internal/app/...` 覆盖：

| 测试 | 证明什么 |
|---|---|
| `TestPipelineUnifiesScalarAndObject` | 标量与复杂值在同一条管道里共存 |
| `TestChangeDetection` | 未变化不上送、变化只上送变化项 |
| `TestObjectKeyOrderIsNotAChange` | 复杂值比较不受 JSON 键顺序影响 |
| `TestSessionReportsAreDrained` | 会话型协议的主动上报能进入同一管道 |
| `TestFailureIsReportedOnce` | 失败也是一种取值，且不刷屏 |
| `TestSingleSourceFailureDoesNotBreakOthers` | 单源故障不拖垮整条管道 |
| `TestProtocolCapabilities` | 协议自描述是前端渲染与能力判断的唯一来源 |

**全部测试不需要串口、MQTT、SQLite。**

## 下一步

1. 把 `adapter/south/modbus`、`adapter/south/dlt645` 实现成 `port.Poller`
2. 把 `branch` 提升为 `app/workflow`（Lua 编排运行时）
3. 实现 `port.Link` + `gateway`（北向连接层：重连 / 离线缓冲 / 幂等）
4. `g698` / `g13762` 实现 `port.Protocol`（先用 tracer bullet 验证契约）

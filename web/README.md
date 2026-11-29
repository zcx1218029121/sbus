# SBUS 控制台前端

Vue 3 + Vite + Element Plus。构建产物通过 `go:embed` 打进 Go 二进制，
与后端**同源**托管——现场是内网/离线环境，多一个静态服务就多一个部署面。

## 开发

```bash
npm install
npm run dev        # http://localhost:5173，/api 代理到 127.0.0.1:9999
```

先在本机跑起后端（端口与 `config.toml` 的 `[local] Port` 一致）。

## 构建

```bash
npm run build      # 产物写入 web/dist
```

**`web/dist` 需要提交到仓库**：`go:embed` 在编译期要求目录存在，
这样没有 Node 的机器（CI、构建机、Docker builder）也能直接 `go build`。

改完前端务必重新 `npm run build` 并提交 `dist`，否则二进制里还是旧页面。

## 页面

| 路径 | 说明 |
|---|---|
| `/models` | 物模型列表 |
| `/models/new` | 新建物模型 |
| `/models/:id` | 编辑物模型（含点位表格） |
| `/channels` | 通道（只读） |

## 与后端的契约

接口在 `/api/v1`，统一返回 `{ code, data, msg }`。

- `code == 200` 成功，`data` 是结果
- 校验失败时 `code != 200`，`data` 是 `configcheck.Report`
  （`{ errors, warnings, issues[] }`），页面把它渲染成错误提示

写入流程是"校验 → 落库 → 只重建受影响的模型"，校验不通过时**不会落库**。

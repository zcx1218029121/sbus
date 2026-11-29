# 刻意不使用 `# syntax=docker/dockerfile:1` 指令：
#   - 本文件没有用到需要新版前端镜像的语法（无 heredoc / RUN --mount）
#   - 该指令会让构建一开始就去拉取 docker/dockerfile 镜像，
#     在内网或 Docker Hub 不可达时直接构建失败

# ============================================================
# 构建阶段
# ============================================================
# 基础镜像可通过 --build-arg 覆盖。默认用官方镜像；
# Docker Hub 不可达时换成镜像源，例如：
#   --build-arg GOLANG_IMAGE=docker.m.daocloud.io/library/golang:1.23-alpine
ARG GOLANG_IMAGE=golang:1.23-alpine
FROM ${GOLANG_IMAGE} AS builder

# 目标平台。用 buildx 时会自动注入；不用 buildx 时用这里的默认值。
ARG TARGETOS=linux
ARG TARGETARCH=arm

ARG VERSION=dev
ARG BUILD_TIME=unknown
ARG GIT_COMMIT=unknown

ENV GO111MODULE=on \
    GOPROXY=https://goproxy.cn,direct \
    CGO_ENABLED=0 \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH}

RUN apk add --no-cache git ca-certificates

WORKDIR /src

# 依赖清单单独占一层：只改代码不会触发重新下载依赖
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# 前端产物已在 web/dist（随仓库提交），go:embed 直接打包，构建阶段不需要 Node。
# 改动前端后务必先 `npm run build` 并提交 dist，否则镜像里仍是旧页面。
RUN go build -trimpath -v \
      -ldflags "-s -w \
        -X main.VERSION=${VERSION} \
        -X main.BUILDTIME=${BUILD_TIME} \
        -X main.BUILDCOMMIT=${GIT_COMMIT}" \
      -o /out/sbus ./cmd

# ============================================================
# 运行阶段
# ============================================================
ARG ALPINE_IMAGE=alpine:3.20
FROM ${ALPINE_IMAGE}

ARG VERSION=dev

RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S -g 10001 sbus \
 && adduser -S -u 10001 -G sbus -h /app sbus \
 && mkdir -p /app/sqldb /app/data \
 && chown -R sbus:sbus /app

# 日志时间戳按本地时区输出；alpine 默认没有 tzdata，不装会全部变成 UTC
ENV TZ=Asia/Shanghai

WORKDIR /app

# 进程级配置，同时是物模型配置首次播种的数据源。
# 之后物模型以 /app/sqldb/config.db 为唯一权威源。
COPY --from=builder /src/config.toml ./config.toml

# Lua 运行库：计算点（Point.Ca）求值需要 resp.lua / json.lua，
# 程序按「可执行文件同级的 lua/ 目录」查找。
COPY --from=builder /src/lua ./lua

COPY --from=builder /out/sbus ./sbus

RUN chown -R sbus:sbus /app

# 非 root 运行。程序只写 /app/data（日志）和 /app/sqldb（4 个库）。
USER sbus

# 端口来自 config.toml 的 [local] Port（默认 :9999）
EXPOSE 9999

# 数据库挂卷：容器重建后物模型配置不丢。
# 卷为空时首次启动会从 config.toml 的 [Devices] / [Model] 播种。
VOLUME ["/app/sqldb"]

LABEL org.opencontainers.image.title="sbus" \
      org.opencontainers.image.description="SBUS 南向设备总线" \
      org.opencontainers.image.version="${VERSION}"

ENTRYPOINT ["./sbus"]
